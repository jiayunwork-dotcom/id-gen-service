package errors

import "fmt"

type ErrorCode int

const (
	CodeSuccess             ErrorCode = 0
	CodeTooManyRequests     ErrorCode = 429
	CodeForbidden           ErrorCode = 403
	CodeServiceUnavailable  ErrorCode = 503
	CodeInternalError       ErrorCode = 1001
	CodeInvalidParam        ErrorCode = 1002
	CodeBusinessKeyNotFound ErrorCode = 1003
	CodeBusinessKeyDisabled ErrorCode = 1004
	CodeClockMovedBackwards ErrorCode = 2001
	CodeClockWaitTimeout    ErrorCode = 2002
	CodeSeqOverflow         ErrorCode = 2003
	CodeSegmentExhausted    ErrorCode = 3001
	CodeSegmentPrefetchFail ErrorCode = 3002
	CodeInvalidSnowflakeID  ErrorCode = 4001
	CodeBatchTooLarge       ErrorCode = 5001
	CodeUnauthorized        ErrorCode = 6001
	CodeTokenInvalid        ErrorCode = 6002
	CodeTokenExpired        ErrorCode = 6003
	CodeTokenRevoked        ErrorCode = 6004
	CodeWorkerIdConflict    ErrorCode = 7001
	CodeQuotaExceeded       ErrorCode = 8001
	CodeRateLimited         ErrorCode = 8002
	CodeRecycleInvalidID    ErrorCode = 8003
	CodeRecycleDuplicate    ErrorCode = 8004
	CodeStartIDUnavailable  ErrorCode = 8005
)

type AppError struct {
	Code    ErrorCode `json:"code"`
	Message string    `json:"message"`
}

func (e *AppError) Error() string {
	return fmt.Sprintf("[%d] %s", e.Code, e.Message)
}

func New(code ErrorCode, msg string) *AppError {
	return &AppError{Code: code, Message: msg}
}

func Newf(code ErrorCode, format string, args ...interface{}) *AppError {
	return &AppError{Code: code, Message: fmt.Sprintf(format, args...)}
}

var (
	ErrForbidden           = New(CodeForbidden, "forbidden")
	ErrServiceUnavailable  = New(CodeServiceUnavailable, "service unavailable")
	ErrInternalError       = New(CodeInternalError, "internal error")
	ErrInvalidParam        = New(CodeInvalidParam, "invalid parameter")
	ErrBusinessKeyNotFound = New(CodeBusinessKeyNotFound, "business key not found, please register first")
	ErrBusinessKeyDisabled = New(CodeBusinessKeyDisabled, "business key is disabled")
	ErrClockMovedBackwards = New(CodeClockMovedBackwards, "clock moved backwards")
	ErrClockWaitTimeout    = New(CodeClockWaitTimeout, "clock wait timeout")
	ErrSeqOverflow         = New(CodeSeqOverflow, "sequence overflow in same millisecond")
	ErrSegmentExhausted    = New(CodeSegmentExhausted, "segment buffer exhausted")
	ErrSegmentPrefetchFail = New(CodeSegmentPrefetchFail, "segment prefetch failed")
	ErrInvalidSnowflakeID  = New(CodeInvalidSnowflakeID, "invalid snowflake id")
	ErrBatchTooLarge       = New(CodeBatchTooLarge, "batch size exceeds 1000 limit")
	ErrUnauthorized        = New(CodeUnauthorized, "unauthorized")
	ErrTokenInvalid        = New(CodeTokenInvalid, "invalid token")
	ErrTokenExpired        = New(CodeTokenExpired, "token expired")
	ErrTokenRevoked        = New(CodeTokenRevoked, "token revoked")
	ErrWorkerIdConflict    = New(CodeWorkerIdConflict, "worker id conflict, reallocating")
	ErrQuotaExceeded       = New(CodeQuotaExceeded, "daily quota exceeded")
	ErrRateLimited         = New(CodeRateLimited, "rate limit exceeded")
	ErrRecycleInvalidID    = New(CodeRecycleInvalidID, "invalid id for recycle")
	ErrRecycleDuplicate    = New(CodeRecycleDuplicate, "id already recycled")
	ErrStartIDUnavailable  = New(CodeStartIDUnavailable, "specified start id is unavailable")
)
