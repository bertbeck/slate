package items

import (
	"errors"

	"gorm.io/gorm/clause"
	"slate/internal/common"
)

var onConflictNothing = clause.OnConflict{DoNothing: true}

func asAPI(err error, target **common.APIError) bool { return errors.As(err, target) }
