package domain

type User struct {
	ID           UserID
	Usename      string
	PasswordHash string
}

func NewUser(username string, passwordHash string) *User {
	return &User{
		ID:           NewUserID(),
		Usename:      username,
		PasswordHash: passwordHash,
	}
}
