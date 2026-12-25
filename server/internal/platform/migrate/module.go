package migrate

import "github.com/bwees/gusset"

// Module runs the migration. internal/app provides its ports and the Importers of the contexts.
var Module = gusset.Module{Name: "migrate", Layers: gusset.Layers{
	"controller": {NewController},
	"service":    {NewService},
}}
