package service

import "errors"

var (
	ErrForbidden        = errors.New("service: not allowed for this role")
	ErrState            = errors.New("service: not allowed in the quote's current state")
	ErrInvalid          = errors.New("service: quote does not pass the rule checks")
	ErrApprovalRequired = errors.New("service: a manager must approve this margin first")
	ErrNothingSelected  = errors.New("service: select a quote first")
)
