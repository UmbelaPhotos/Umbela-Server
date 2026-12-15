package server

import (
	"context"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
	"uuid"

	"connectrpc.com/connect"

	pb "umbela-server/internal/api/pb"
	"umbela-server/internal/api/pb/pbconnect"
	"umbela-server/internal/vault"
)

func TestSync(t *testing.T) {
	dir := t.TempDir()
	s := vault.NewVault(filepath.Join(dir, "user.db"), filepath.Join(dir, "files"))
	if err := s.SetUp(); err != nil {
		t.Fatal(err)
	}
	defer s.ShutDown()
	mux := http.NewServeMux()
	mux.Handle(pbconnect.NewSyncServiceHandler(NewSyncServer(s)))
	web := httptest.NewServer(mux)
	defer web.Close()
	client := pbconnect.NewSyncServiceClient(web.Client(), web.URL)
	ctx := context.Background()

	name, id := uuid.NewV4().String(), uuid.NewV4().String()
	data := make([]byte, 3*chunkSize+1)
	if _, err := client.PutFile(ctx, connect.NewRequest(&pb.PutFileRequest{Name: name, Data: data})); err != nil {
		t.Fatal(err)
	}
	stream, err := client.GetFile(ctx, connect.NewRequest(&pb.GetFileRequest{Name: name}))
	if err != nil {
		t.Fatal(err)
	}
	total := 0
	for stream.Receive() {
		total += len(stream.Msg().GetData())
	}
	if stream.Err() != nil || total != len(data) {
		t.Fatalf("got %d bytes: %v", total, stream.Err())
	}

	put := func(op *pb.Op, remove ...string) (*pb.PutResponse, error) {
		res, err := client.Put(ctx, connect.NewRequest(&pb.PutRequest{Ops: []*pb.Op{op}, RemoveFiles: remove}))
		if err != nil {
			return nil, err
		}
		return res.Msg, nil
	}
	first, err := put(&pb.Op{Id: id, Data: []byte("x"), IsPhoto: true})
	if err != nil || len(first.Applied) != 1 {
		t.Fatal(first, err)
	}
	// A collision keeps the files it wanted to remove.
	clash, err := put(&pb.Op{Id: id, Deleted: true}, name)
	if err != nil || len(clash.Conflicts) != 1 || len(clash.Applied) != 0 {
		t.Fatal(clash, err)
	}
	if _, err := s.ReadFile(name); err != nil {
		t.Fatal("the file was removed by a write that did not happen")
	}
	if _, err := put(&pb.Op{Id: id, BaseSeq: first.Applied[0].Seq, Deleted: true}, "../server.bin"); connect.CodeOf(err) != connect.CodeInvalidArgument {
		t.Fatal(err)
	}
	if _, err := put(&pb.Op{Id: id, BaseSeq: first.Applied[0].Seq, Deleted: true}, name); err != nil {
		t.Fatal(err)
	}
	if _, err := s.ReadFile(name); err == nil {
		t.Fatal("the file is still there")
	}
	changes, err := client.Changes(ctx, connect.NewRequest(&pb.ChangesRequest{}))
	if err != nil || len(changes.Msg.Rows) != 1 || !changes.Msg.Rows[0].Deleted || changes.Msg.LastSeq != changes.Msg.Rows[0].Seq {
		t.Fatal(changes, err)
	}
}
