package pathutil

import "strings"

// APIPrefix 是全部 API 路由共用的路径前缀。
const APIPrefix = "/api"

// IsAPIPath 判断路径是否为 /api 或位于 /api/ 之下。
func IsAPIPath(p string) bool {
	return p == APIPrefix || strings.HasPrefix(p, APIPrefix+"/")
}
