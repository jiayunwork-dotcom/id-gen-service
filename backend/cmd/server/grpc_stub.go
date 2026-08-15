package main

import (
	"context"
	"google.golang.org/grpc"
)

type UnimplementedIDGenServiceServer struct{}

type IDGenServiceServer interface {
	GenerateID(context.Context, *GenerateIDRequest) (*GenerateIDResponse, error)
	GenerateBatchID(context.Context, *GenerateBatchIDRequest) (*GenerateBatchIDResponse, error)
	DecodeSnowflake(context.Context, *DecodeSnowflakeRequest) (*DecodeSnowflakeResponse, error)
	mustEmbedUnimplementedIDGenServiceServer()
}

func (UnimplementedIDGenServiceServer) GenerateID(context.Context, *GenerateIDRequest) (*GenerateIDResponse, error) {
	return nil, nil
}
func (UnimplementedIDGenServiceServer) GenerateBatchID(context.Context, *GenerateBatchIDRequest) (*GenerateBatchIDResponse, error) {
	return nil, nil
}
func (UnimplementedIDGenServiceServer) DecodeSnowflake(context.Context, *DecodeSnowflakeRequest) (*DecodeSnowflakeResponse, error) {
	return nil, nil
}
func (UnimplementedIDGenServiceServer) mustEmbedUnimplementedIDGenServiceServer() {}

type GenerateIDRequest struct {
	BizKey string `json:"biz_key"`
}
type GenerateIDResponse struct {
	Id      int64  `json:"id"`
	Code    int32  `json:"code"`
	Message string `json:"message"`
}
type GenerateBatchIDRequest struct {
	BizKey string `json:"biz_key"`
	Count  int32  `json:"count"`
}
type GenerateBatchIDResponse struct {
	Ids     []int64 `json:"ids"`
	Count   int32   `json:"count"`
	Code    int32   `json:"code"`
	Message string  `json:"message"`
}
type DecodeSnowflakeRequest struct {
	Id int64 `json:"id"`
}
type DecodeSnowflakeResponse struct {
	Timestamp int64  `json:"timestamp"`
	Datetime  string `json:"datetime"`
	WorkerId  int64  `json:"worker_id"`
	Sequence  int64  `json:"sequence"`
	Code      int32  `json:"code"`
	Message   string `json:"message"`
}

func RegisterIDGenServiceServer(s *grpc.Server, srv IDGenServiceServer) {
	s.RegisterService(&_IDGenService_serviceDesc, srv)
}

func _IDGenService_GenerateID_Handler(srv interface{}, ctx context.Context, dec func(interface{}) error, interceptor grpc.UnaryServerInterceptor) (interface{}, error) {
	in := new(GenerateIDRequest)
	if err := dec(in); err != nil {
		return nil, err
	}
	if interceptor == nil {
		return srv.(IDGenServiceServer).GenerateID(ctx, in)
	}
	info := &grpc.UnaryServerInfo{
		Server:     srv,
		FullMethod: "/idgen.IDGenService/GenerateID",
	}
	handler := func(ctx context.Context, req interface{}) (interface{}, error) {
		return srv.(IDGenServiceServer).GenerateID(ctx, req.(*GenerateIDRequest))
	}
	return interceptor(ctx, in, info, handler)
}

func _IDGenService_GenerateBatchID_Handler(srv interface{}, ctx context.Context, dec func(interface{}) error, interceptor grpc.UnaryServerInterceptor) (interface{}, error) {
	in := new(GenerateBatchIDRequest)
	if err := dec(in); err != nil {
		return nil, err
	}
	if interceptor == nil {
		return srv.(IDGenServiceServer).GenerateBatchID(ctx, in)
	}
	info := &grpc.UnaryServerInfo{
		Server:     srv,
		FullMethod: "/idgen.IDGenService/GenerateBatchID",
	}
	handler := func(ctx context.Context, req interface{}) (interface{}, error) {
		return srv.(IDGenServiceServer).GenerateBatchID(ctx, req.(*GenerateBatchIDRequest))
	}
	return interceptor(ctx, in, info, handler)
}

func _IDGenService_DecodeSnowflake_Handler(srv interface{}, ctx context.Context, dec func(interface{}) error, interceptor grpc.UnaryServerInterceptor) (interface{}, error) {
	in := new(DecodeSnowflakeRequest)
	if err := dec(in); err != nil {
		return nil, err
	}
	if interceptor == nil {
		return srv.(IDGenServiceServer).DecodeSnowflake(ctx, in)
	}
	info := &grpc.UnaryServerInfo{
		Server:     srv,
		FullMethod: "/idgen.IDGenService/DecodeSnowflake",
	}
	handler := func(ctx context.Context, req interface{}) (interface{}, error) {
		return srv.(IDGenServiceServer).DecodeSnowflake(ctx, req.(*DecodeSnowflakeRequest))
	}
	return interceptor(ctx, in, info, handler)
}

var _IDGenService_serviceDesc = grpc.ServiceDesc{
	ServiceName: "idgen.IDGenService",
	HandlerType: (*IDGenServiceServer)(nil),
	Methods: []grpc.MethodDesc{
		{
			MethodName: "GenerateID",
			Handler:    _IDGenService_GenerateID_Handler,
		},
		{
			MethodName: "GenerateBatchID",
			Handler:    _IDGenService_GenerateBatchID_Handler,
		},
		{
			MethodName: "DecodeSnowflake",
			Handler:    _IDGenService_DecodeSnowflake_Handler,
		},
	},
	Streams:  []grpc.StreamDesc{},
	Metadata: "idgen.proto",
}
