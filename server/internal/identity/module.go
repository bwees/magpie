package identity

import "github.com/bwees/gusset"

// Module has the constructors of Identity. The application also needs session.Module[Session].
var Module = gusset.Module{Name: "identity", Layers: gusset.Layers{
	"controller": {NewController, NewSignIn, NewSetupGate},
	"service":    {NewService, NewSetupService},
	"repository": {NewRepository, NewSessionRepository},
}}
