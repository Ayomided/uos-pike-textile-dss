package user

type User struct {
	ID   int64
	Name string
	Role UserRole
}

type UserRole string

const (
	RoleDesigner UserRole = "designer"
	RolePlanner  UserRole = "planner"
	RoleManager  UserRole = "manager"
)

type WorkerRole string

const (
	WorkerOperative  WorkerRole = "operative"
	WorkerTechnician WorkerRole = "technician"
)

func (u UserRole) String() string {
	return string(u)
}

func (w WorkerRole) String() string {
	return string(w)
}
