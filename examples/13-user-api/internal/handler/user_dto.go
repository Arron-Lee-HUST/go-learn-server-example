package handler

import (
	"time"

	"example.com/user-api/internal/domain"
)

// userResponse is the public API representation. Keeping it separate from the
// persistence/domain model prevents future internal fields (such as password
// hashes or security flags) from leaking through JSON serialization.
type userResponse struct {
	ID int64 `json:"id"`
	Name string `json:"name"`
	Email string `json:"email"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

func toUserResponse(user domain.User) userResponse {
	return userResponse{ID:user.ID,Name:user.Name,Email:user.Email,CreatedAt:user.CreatedAt,UpdatedAt:user.UpdatedAt}
}

func toUserResponses(users []domain.User) []userResponse {
	out:=make([]userResponse,0,len(users))
	for _,user:=range users { out=append(out,toUserResponse(user)) }
	return out
}
