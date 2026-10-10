package sprints

import (
	"encoding/json"
	"errors"

	"slate/internal/common"
)

func jsonUnmarshal(j common.JSON, v any) error { return json.Unmarshal(j, v) }

func asAPI(err error, target **common.APIError) bool { return errors.As(err, target) }
