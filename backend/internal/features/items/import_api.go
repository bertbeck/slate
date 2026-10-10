package items

import (
	"github.com/gin-gonic/gin"

	"slate/internal/common"
	"slate/internal/features/projects"
)

// ImportCreate creates an item for the importer: relaxed validation, preserved dates and source.
func (s *Service) ImportCreate(a *common.Actor, p *projects.Project, req CreateRequest) (*Item, error) {
	req.Import = true
	return s.create(a, p, req)
}

// ParseFilter exposes the query-string filter parser to the exporter.
func ParseFilter(c *gin.Context) Filter { return parseFilter(c) }
