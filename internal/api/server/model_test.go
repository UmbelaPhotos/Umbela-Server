package server

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"connectrpc.com/connect"

	pb "umbela-server/internal/api/pb"
	"umbela-server/internal/api/pb/pbconnect"
	"umbela-server/internal/faces"
)

func TestGetModel(t *testing.T) {
	mux := http.NewServeMux()
	mux.Handle(pbconnect.NewSyncServiceHandler(NewSyncServer(nil)))
	web := httptest.NewServer(mux)
	defer web.Close()
	client := pbconnect.NewSyncServiceClient(web.Client(), web.URL)

	get := func(name string, offset int64) ([]byte, error) {
		stream, err := client.GetModel(context.Background(), connect.NewRequest(&pb.GetModelRequest{Name: name, Offset: offset}))
		if err != nil {
			return nil, err
		}
		var out []byte
		for stream.Receive() {
			out = append(out, stream.Msg().GetData()...)
		}
		return out, stream.Err()
	}
	whole := faces.Bundled(faces.DetectorFile)
	got, err := get(faces.DetectorFile, 0)
	if err != nil || !bytes.Equal(got, whole) {
		t.Fatal(len(got), err)
	}
	if got, err = get(faces.DetectorFile, 100000); err != nil || !bytes.Equal(got, whole[100000:]) {
		t.Fatal(len(got), err)
	}
	if _, err = get("../user.db", 0); connect.CodeOf(err) != connect.CodeNotFound {
		t.Fatal(err)
	}
	if _, err = get(faces.DetectorFile, int64(len(whole))+1); connect.CodeOf(err) != connect.CodeOutOfRange {
		t.Fatal(err)
	}
}
