package service

import (
	"context"
	"errors"
	"testing"

	"example.com/user-api/internal/domain"
)

type fakeUsers struct { users map[int64]domain.User; next int64 }
func newFakeUsers() *fakeUsers { return &fakeUsers{users:map[int64]domain.User{}, next:1} }
func (f *fakeUsers) Create(_ context.Context, u domain.User) (domain.User,error) { for _, old := range f.users { if old.Email==u.Email { return domain.User{},ErrEmailExists } }; u.ID=f.next; f.next++; f.users[u.ID]=u; return u,nil }
func (f *fakeUsers) GetByID(_ context.Context,id int64)(domain.User,error){ u,ok:=f.users[id]; if !ok{return domain.User{},ErrNotFound};return u,nil }
func (f *fakeUsers) List(_ context.Context,page,size int)([]domain.User,int64,error){ out:=make([]domain.User,0,len(f.users));for _,u:=range f.users{out=append(out,u)};return out,int64(len(out)),nil }
func (f *fakeUsers) Update(_ context.Context,u domain.User)(domain.User,error){if _,ok:=f.users[u.ID];!ok{return domain.User{},ErrNotFound};f.users[u.ID]=u;return u,nil}
func (f *fakeUsers) Delete(_ context.Context,id int64)error{if _,ok:=f.users[id];!ok{return ErrNotFound};delete(f.users,id);return nil}

func TestCreateNormalizesUser(t *testing.T) {
	s := NewUserService(newFakeUsers())
	got,err:=s.Create(context.Background(),"  Alice  "," ALICE@Example.com ")
	if err!=nil {t.Fatal(err)}
	if got.Name!="Alice" || got.Email!="alice@example.com" {t.Fatalf("user = %#v",got)}
}
func TestCreateRejectsInvalidData(t *testing.T) {
	s:=NewUserService(newFakeUsers())
	_,err:=s.Create(context.Background(),"A","not-an-email")
	if !errors.Is(err,ErrInvalidUser){t.Fatalf("error = %v",err)}
}
func TestCreateRejectsMalformedEmail(t *testing.T) {
	s := NewUserService(newFakeUsers())
	for _, email := range []string{"missing-at", "a@", "@example.com", "Alice <alice@example.com>"} {
		if _, err := s.Create(context.Background(), "Alice", email); !errors.Is(err, ErrInvalidUser) {
			t.Errorf("email %q error = %v, want ErrInvalidUser", email, err)
		}
	}
}

func TestListClampsPageSize(t *testing.T) {
	s:=NewUserService(newFakeUsers())
	_,_,err:=s.List(context.Background(),0,1000)
	if err!=nil {t.Fatal(err)}
}
\nfunc TestListRejectsOverflowingOffset(t *testing.T) {\n\ts := NewUserService(newFakeUsers())\n\tmaxInt := int(^uint(0) >> 1)\n\tif _, _, err := s.List(context.Background(), maxInt, 100); !errors.Is(err, ErrInvalidPage) {\n\t\tt.Fatalf("error = %v, want ErrInvalidPage", err)\n\t}\n}\n