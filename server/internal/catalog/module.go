package catalog

import "github.com/bwees/gusset"

// Module has the constructors of Catalog.
var Module = gusset.Module{Name: "catalog", Layers: gusset.Layers{
	"controller": {NewController, NewScanReviewController},
	"service":    {NewService},
	"repository": {NewRepository, NewImageCache},
}}
