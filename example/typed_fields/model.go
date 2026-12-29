//go:generate go tool lormgen model.go

package typedfields

import "github.com/yvvlee/lorm"

type Member struct {
	lorm.UnimplementedTable `lorm:"members"`
	ID                      int64 `lorm:"id,primary_key,auto_increment"`
	Age                     lorm.Field[int]
	Active                  lorm.Field[bool]
	Bio                     lorm.Field[string]
	Profile                 lorm.Field[map[string]string] `lorm:"profile,json"`
}
