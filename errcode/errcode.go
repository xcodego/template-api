package errcode

import "github.com/xcodego/shark/sharkerror"

var (
	Success       = &sharkerror.Error{Code: 0, Msg: "成功"}
	UnKnownError  = &sharkerror.Error{Code: 1, Msg: "未知错误"}
	InvalidParams = &sharkerror.Error{Code: 2, Msg: "参数错误"}
)
