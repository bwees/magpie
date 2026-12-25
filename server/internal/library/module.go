package library

import (
	"github.com/bwees/gusset"
)

// Module has the constructors of Library.
var Module = gusset.Module{Name: "library", Layers: gusset.Layers{
	"controller": {NewController, NewScanController, NewStorageController},
	"service":    {NewService},
	"repository": {NewRepository},
}}
