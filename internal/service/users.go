package service

import "adediiji.uk/uos-pike-textile-dss/internal/user"

func DemoUsers() []user.User {
	return []user.User{
		{ID: 85, Name: "Charlie Day", Role: user.RoleDesigner},
		{ID: 12, Name: "Priya Shah", Role: user.RolePlanner},
		{ID: 7, Name: "Morgan Reid", Role: user.RoleManager},
	}
}
