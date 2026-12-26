package requests

import (
	"github.com/bwees/gusset"
)

// Module has the constructors of Requests.
var Module = gusset.Module{Name: "requests", Layers: gusset.Layers{
	"controller": {NewController},
	"service":    {NewService},
	"repository": {NewRepository},
}}
