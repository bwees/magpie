package backup

import (
	"context"
	"net/http"
	"time"

	"magpie/internal/domain"
	"magpie/internal/platform/db"

	"github.com/bwees/gusset"
	"github.com/bwees/gusset/web"
)

type BackupResponse struct {
	Name      string        `json:"name"`
	Kind      db.BackupKind `json:"kind"`
	CreatedAt time.Time     `json:"createdAt"`
	Size      int64         `json:"size"`
}

type BackupByName struct {
	Name string `path:"name"`
}

type RestoreResponse struct {
	Restarting bool `json:"restarting"`
}

type Controller struct {
	service *Service
}

func NewController(s *Service) *Controller {
	return &Controller{service: s}
}

func (c *Controller) RegisterRoutes(r *web.Router) {
	admin := web.Needs(domain.PermissionAdmin)
	r.Get("/platform/backups", c.list, web.Route{Access: admin, ID: "listBackups", Summary: "List database backups, newest first (admin)"})
	r.Post("/platform/backups", c.create, web.Route{Access: admin, ID: "createBackup", Summary: "Back up the database now (admin)", Timeout: dailyTimeout})
	r.Post("/platform/backups/{name}/restore", c.restore, web.Route{Access: admin, Status: http.StatusAccepted, ID: "restoreBackup", Summary: "Restore a backup and restart the server (admin)", Timeout: dailyTimeout})
}

func (c *Controller) list(context.Context, gusset.None) ([]BackupResponse, error) {
	backups, err := c.service.List()
	if err != nil {
		return nil, err
	}
	response := make([]BackupResponse, 0, len(backups))
	for _, b := range backups {
		response = append(response, BackupResponse(b))
	}
	return response, nil
}

func (c *Controller) create(ctx context.Context, _ gusset.None) (BackupResponse, error) {
	backup, err := c.service.Manual(ctx)
	return BackupResponse(backup), err
}

func (c *Controller) restore(_ context.Context, in BackupByName) (RestoreResponse, error) {
	return RestoreResponse{Restarting: true}, c.service.Restore(in.Name)
}
