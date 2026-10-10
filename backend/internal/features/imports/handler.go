package imports

import (
	"github.com/gin-gonic/gin"

	"slate/internal/common"
)

// Register mounts POST /projects/:p/import on the workspace-scoped group.
func Register(scoped *gin.RouterGroup, s *Service) {
	scoped.POST("/projects/:p/import", func(c *gin.Context) {
		a, _ := common.ActorFrom(c)
		fh, err := c.FormFile("file")
		if err != nil {
			common.Fail(c, common.ErrBadRequest("attach the Jira CSV as the 'file' field"))
			return
		}
		f, err := fh.Open()
		if err != nil {
			common.Fail(c, common.ErrBadRequest("could not read the file"))
			return
		}
		defer f.Close()
		data, err := readUpload(f)
		if err != nil {
			common.Fail(c, err)
			return
		}
		mapping, err := ParseMapping(c.PostForm("mapping"))
		if err != nil {
			common.Fail(c, err)
			return
		}
		dry := c.PostForm("dry_run") != "false"
		rep, err := s.Run(a, c.Param("p"), data, fh.Filename, mapping, dry)
		if err != nil {
			common.Fail(c, err)
			return
		}
		common.OK(c, rep)
	})
}
