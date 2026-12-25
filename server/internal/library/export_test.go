package library

import (
	"context"

	"magpie/internal/library/api/contracttest"
	"magpie/internal/platform/db"
)

// SeedFiles stores contract-suite files, with a root folder per distinct root path.
func SeedFiles(ctx context.Context, d *db.DB, files []contracttest.StoredFile) error {
	return d.Write(ctx, func(ctx context.Context) error {
		roots := map[string]string{}
		for _, f := range files {
			id, ok := roots[f.File.RootFolder]
			if !ok {
				var rows []rootFolderRow
				if err := d.Conn(ctx).Where("path = ?", f.File.RootFolder).Find(&rows).Error; err != nil {
					return err
				}
				if len(rows) > 0 {
					id = rows[0].ID
				} else {
					id = f.File.RootFolder
					if err := insertRootFolder(d.Conn(ctx), RootFolder{ID: id, Path: f.File.RootFolder}, f.File.ImportedAt); err != nil {
						return err
					}
				}
				roots[f.File.RootFolder] = id
			}
			if err := insertMediaFile(d.Conn(ctx), storedFile{MediaFile: f.File, RootFolderID: id, ETag: f.ETag}); err != nil {
				return err
			}
		}
		return nil
	})
}
