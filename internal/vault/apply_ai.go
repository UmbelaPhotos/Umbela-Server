package vault

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	stdimage "image"
	"path/filepath"
	"runtime"
	"slices"
	"uuid"

	"umbela-server/internal/ai"
	pb "umbela-server/internal/api/pb"
	"umbela-server/internal/crypto"
	"umbela-server/internal/faces"
	"umbela-server/internal/image"
	"umbela-server/internal/search"

	"github.com/schollz/progressbar/v3"
)

// The models look at photos reduced to this size at most.
const aiMaxSide = 1920

// ApplyAI runs the models over the photos still missing them. It works with the
// server running or not.
func ApplyAI(ctx context.Context, dbPath, filesDir string, KEK []byte, oldFilesDirs ...string) error {
	userVault := NewVault(dbPath, filesDir, oldFilesDirs...)
	if err := userVault.SetUp(); err != nil {
		return err
	}
	defer func() {
		if err := userVault.ShutDown(); err != nil {
			fmt.Printf("closing vault: %v\n", err)
		}
	}()
	return (&photoAdder{vault: userVault, kek: KEK}).applyAI(ctx, nil)
}

// library is what the models need to know of the vault.
type library struct {
	photos map[string]*pb.PhotoItem
	people map[string]*pb.PersonItem
	models map[string]*pb.ModelItem // those the user added
}

func (a *photoAdder) library(ctx context.Context) (*library, error) {
	l := &library{
		photos: map[string]*pb.PhotoItem{},
		people: map[string]*pb.PersonItem{},
		models: map[string]*pb.ModelItem{},
	}
	var since int64
	for {
		rows, _, more, err := a.vault.Changes(ctx, since, 1000)
		if err != nil {
			return nil, err
		}
		for _, row := range rows {
			since = row.Seq
			if row.Deleted {
				continue
			}
			item, err := a.open(row.ID, row.Data)
			if err != nil {
				return nil, fmt.Errorf("opening row %s: %w", row.ID, err)
			}
			if photo := item.GetPhoto(); photo != nil {
				l.photos[row.ID] = photo
			}
			if person := item.GetPerson(); person != nil {
				l.people[row.ID] = person
			}
			if model := item.GetModel(); model != nil {
				l.models[row.ID] = model
			}
		}
		if !more {
			return l, nil
		}
	}
}

func (l *library) groups() *faces.Groups {
	groups := &faces.Groups{}
	for id, photo := range l.photos {
		for _, f := range photo.Faces {
			embedding, err := faces.DecodeEmbedding(f.Embedding)
			person := l.people[f.PersonId]
			if err != nil || person == nil {
				continue
			}
			groups.Add(f.PersonId, person.Name, id, embedding)
		}
	}
	return groups
}

// modelSet is what runs over the photos.
type modelSet struct {
	faces  *faces.Engine
	search *search.ImageEncoder // nil: the model is not there
	own    map[string]*ai.Labeler
}

func (m *modelSet) Close() {
	m.faces.Close()
	if m.search != nil {
		m.search.Close()
	}
	for _, labeler := range m.own {
		labeler.Close()
	}
}

// loadModels loads the bundled models and those of the user.
func (a *photoAdder) loadModels(l *library) (*modelSet, error) {
	engine, err := faces.NewEngine(faces.LibraryPath())
	if err != nil {
		return nil, err
	}
	m := &modelSet{faces: engine, own: map[string]*ai.Labeler{}}

	// Without the search model the rest still runs.
	if dir, err := search.ModelsDir(); err != nil {
		fmt.Printf("Search is off: %v\n", err)
	} else if m.search, err = search.NewImageEncoder(filepath.Join(dir, search.ImageModelFile)); err != nil {
		m.Close()
		return nil, err
	}

	for id, item := range l.models {
		labeler, err := a.loadModel(item)
		if err != nil {
			fmt.Printf("Model %q is off: %v\n", item.Name, err)
			continue
		}
		m.own[id] = labeler
	}
	return m, nil
}

// loadModel puts the parts of a model of the user together and checks that it
// is the file that was added.
func (a *photoAdder) loadModel(item *pb.ModelItem) (*ai.Labeler, error) {
	data := make([]byte, 0, item.Size)
	for _, name := range item.PartNames {
		sealed, err := a.vault.ReadFile(name)
		if err != nil {
			return nil, fmt.Errorf("reading the model: %w", err)
		}
		part, err := crypto.OpenGCM(sealed, a.kek, []byte(name))
		if err != nil {
			return nil, fmt.Errorf("decrypting the model: %w", err)
		}
		data = append(data, part...)
	}
	if hash := sha256.Sum256(data); hex.EncodeToString(hash[:]) != item.Sha256 {
		return nil, errors.New("its file is not the one that was added")
	}
	return ai.NewLabeler(data, item.Detection, item.Threshold)
}

// missing is what has not looked at a photo yet.
type missing struct {
	faces, search bool
	own           []string // ids of the user's models
}

func (m *modelSet) missing(photo *pb.PhotoItem) missing {
	todo := missing{
		faces:  photo.FaceModel != faces.ModelID,
		search: m.search != nil && photo.SearchModel != search.ImageModelHash,
	}
	for id := range m.own {
		done := slices.ContainsFunc(photo.ModelResults, func(r *pb.ModelResult) bool { return r.ModelId == id })
		if !done {
			todo.own = append(todo.own, id)
		}
	}
	return todo
}

func (t missing) any() bool { return t.faces || t.search || len(t.own) > 0 }

// decoded is a photo ready for the models.
type decoded struct {
	id  string
	img stdimage.Image // nil: it cannot be decoded
	err error          // it could not be read
}

// decode reads the photos on every core, ahead of the models.
func (a *photoAdder) decode(ctx context.Context, l *library, ids []string) <-chan decoded {
	jobs := make(chan string)
	// Few, decoded photos are big.
	out := make(chan decoded, 2)
	for range runtime.NumCPU() {
		go func() {
			for id := range jobs {
				select {
				case out <- a.decodePhoto(id, l.photos[id]):
				case <-ctx.Done():
					return
				}
			}
		}()
	}
	go func() {
		defer close(jobs)
		for _, id := range ids {
			select {
			case jobs <- id:
			case <-ctx.Done():
				return
			}
		}
	}()
	return out
}

func (a *photoAdder) decodePhoto(id string, photo *pb.PhotoItem) decoded {
	sealed, err := a.vault.ReadFile(photo.OrigName)
	if err != nil {
		return decoded{id: id, err: fmt.Errorf("reading photo: %w", err)}
	}
	plain, err := crypto.OpenGCM(sealed, a.kek, []byte(photo.OrigName))
	if err != nil {
		return decoded{id: id, err: fmt.Errorf("decrypting photo: %w", err)}
	}
	defer crypto.CleanBytes(plain)

	img, err := image.Decode(plain, aiMaxSide)
	if err != nil {
		fmt.Printf("\n%s: %v\n", photo.Filename, err)
		return decoded{id: id}
	}
	return decoded{id: id, img: img}
}

// applyAI analyzes the photos in only, or every one missing a model when nil.
func (a *photoAdder) applyAI(ctx context.Context, only []string) error {
	l, err := a.library(ctx)
	if err != nil {
		return err
	}
	ids := only
	if ids == nil {
		for id := range l.photos {
			ids = append(ids, id)
		}
	}

	m, err := a.loadModels(l)
	if err != nil {
		return err
	}
	defer m.Close()

	var pending []string
	for _, id := range ids {
		photo := l.photos[id]
		if photo != nil && photo.TrashedAt == 0 && m.missing(photo).any() {
			pending = append(pending, id)
		}
	}
	if len(pending) == 0 {
		fmt.Println("Every photo is already analyzed")
		return nil
	}

	groups := l.groups()
	bar := progressbar.Default(int64(len(pending)), "Analyzing photos")
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	photos := a.decode(ctx, l, pending)
	for range pending {
		var photo decoded
		select {
		case photo = <-photos:
		case <-ctx.Done():
			return ctx.Err()
		}
		err := photo.err
		if err == nil {
			err = a.analyze(ctx, photo.id, photo.img, m.missing(l.photos[photo.id]), groups, m)
		}
		if err != nil {
			fmt.Printf("\nerror analyzing %s: %v\n", l.photos[photo.id].Filename, err)
		}
		_ = bar.Add(1)
	}
	return a.joinPeople(ctx)
}

// analyze runs what is missing over a photo and saves it. A photo that could
// not be decoded is marked as done, not tried forever.
func (a *photoAdder) analyze(ctx context.Context, id string, img stdimage.Image, todo missing, groups *faces.Groups, m *modelSet) error {
	var found []faces.Face
	var vector []float32
	var results []*pb.ModelResult
	var err error
	if img != nil && todo.faces {
		if found, err = m.faces.Analyze(img); err != nil {
			return err
		}
	}
	if img != nil && todo.search {
		if vector, err = m.search.Encode(img); err != nil {
			return err
		}
	}
	for _, modelID := range todo.own {
		result := &pb.ModelResult{}
		if img != nil {
			if result, err = m.own[modelID].Analyze(img); err != nil {
				return err
			}
		}
		result.ModelId = modelID
		results = append(results, result)
	}

	// A person cannot appear twice in the same photo.
	var inPhoto []*pb.FaceInPhoto
	taken := map[string]bool{}
	for _, f := range found {
		personID, known := groups.Match(f.Embedding, taken)
		if !known {
			personID = uuid.NewV4().String()
			written, err := a.put(ctx, personID, 0, &pb.Item{Kind: &pb.Item_Person{
				Person: &pb.PersonItem{CoverPhotoId: id},
			}})
			if err != nil {
				return fmt.Errorf("saving person: %w", err)
			}
			if !written {
				return errBusy
			}
		}
		taken[personID] = true
		groups.Add(personID, "", id, f.Embedding)

		size := img.Bounds()
		w, h := float32(size.Dx()), float32(size.Dy())
		inside := func(v float32) float32 { return min(max(v, 0), 1) }
		inPhoto = append(inPhoto, &pb.FaceInPhoto{
			PersonId:   personID,
			MinX:       inside(f.Box.X1 / w),
			MinY:       inside(f.Box.Y1 / h),
			MaxX:       inside(f.Box.X2 / w),
			MaxY:       inside(f.Box.Y2 / h),
			Confidence: f.Score,
			Embedding:  faces.EncodeEmbedding(f.Embedding),
		})
	}

	return a.update(ctx, id, func(item *pb.Item) bool {
		p := item.GetPhoto()
		if p == nil {
			return false
		}
		if todo.faces {
			p.FaceModel, p.Faces = faces.ModelID, inPhoto
		}
		if todo.search {
			p.SearchModel, p.SearchVector = search.ImageModelHash, faces.EncodeEmbedding(vector)
		}
		// The phone may have run one meanwhile.
		for _, r := range results {
			done := slices.ContainsFunc(p.ModelResults, func(old *pb.ModelResult) bool { return old.ModelId == r.ModelId })
			if !done {
				p.ModelResults = append(p.ModelResults, r)
			}
		}
		return true
	})
}

// joinPeople merges the people that turned out to be the same individual.
func (a *photoAdder) joinPeople(ctx context.Context) error {
	l, err := a.library(ctx)
	if err != nil {
		return err
	}
	for _, join := range l.groups().Joins() {
		for id, photo := range l.photos {
			if !hasPerson(photo, join.From) {
				continue
			}
			err := a.update(ctx, id, func(item *pb.Item) bool {
				for _, f := range item.GetPhoto().GetFaces() {
					if f.PersonId == join.From {
						f.PersonId = join.Into
					}
				}
				return true
			})
			if err != nil {
				return err
			}
			for _, f := range photo.Faces {
				if f.PersonId == join.From {
					f.PersonId = join.Into
				}
			}
		}

		name := l.people[join.From].GetName()
		if name != "" {
			err := a.update(ctx, join.Into, func(item *pb.Item) bool {
				p := item.GetPerson()
				if p == nil || p.Name != "" {
					return false
				}
				p.Name = name
				return true
			})
			if err != nil {
				return err
			}
		}
		row, err := a.vault.Get(ctx, join.From)
		if err != nil {
			return err
		}
		if row != nil && !row.Deleted {
			if _, _, err := a.vault.Put(ctx, []Op{{ID: join.From, BaseSeq: row.Seq, Deleted: true}}); err != nil {
				return err
			}
		}
	}
	return nil
}

func hasPerson(photo *pb.PhotoItem, personID string) bool {
	for _, f := range photo.Faces {
		if f.PersonId == personID {
			return true
		}
	}
	return false
}
