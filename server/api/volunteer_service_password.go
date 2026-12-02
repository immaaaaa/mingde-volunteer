package api

import (
	"context"
	"errors"
	"time"

	"connectrpc.com/connect"
	"golang.org/x/crypto/bcrypt"
	"google.golang.org/genproto/googleapis/rpc/errdetails"
	"google.golang.org/protobuf/types/known/emptypb"

	"github.com/usememos/memos/internal/clientip"
	pb "github.com/usememos/memos/proto/gen/api"
	"github.com/usememos/memos/store"
)

func (s *volunteerService) ChangePassword(ctx context.Context, req *connect.Request[pb.VolunteerChangePasswordRequest]) (*connect.Response[emptypb.Empty], error) {
	account, err := s.api.fetchCurrentUser(ctx)
	if err != nil {
		return emptyResponse(err)
	}
	if account == nil {
		return nil, connect.NewError(connect.CodeUnauthenticated, errors.New("请先登录"))
	}
	if _, err := s.store.Actor(ctx, schoolAccount(account)); err != nil {
		return emptyResponse(err)
	}

	current, next := req.Msg.GetCurrentPassword(), req.Msg.GetNewPassword()
	if len(next) < schoolPasswordMinBytes || len(next) > schoolPasswordMaxBytes {
		return nil, connect.NewError(connect.CodeInvalidArgument, errors.New("新密码长度须为 8–72 字节"))
	}
	attempt, err := s.api.reserveSignIn(clientip.FromContext(ctx), account.Username)
	if err != nil {
		return nil, convertGRPCError(err)
	}
	if current == "" || len(current) > schoolPasswordMaxBytes || bcrypt.CompareHashAndPassword([]byte(account.PasswordHash), []byte(current)) != nil {
		invalid := connect.NewError(connect.CodeInvalidArgument, errors.New("当前密码不正确"))
		if detail, err := connect.NewErrorDetail(&errdetails.ErrorInfo{Reason: "CURRENT_PASSWORD_INCORRECT", Domain: errorInfoDomain}); err == nil {
			invalid.AddDetail(detail)
		}
		return nil, invalid
	}
	attempt.succeeded()
	if next == current {
		return nil, connect.NewError(connect.CodeInvalidArgument, errors.New("新密码须与当前密码不同"))
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(next), bcrypt.DefaultCost)
	if err != nil {
		return emptyResponse(err)
	}
	newHash, nowSec := string(hash), time.Now().Unix()
	_, err = s.api.Store.UpdateUser(ctx, &store.UpdateUser{
		ID: account.ID, UpdatedTs: &nowSec, PasswordHash: &newHash, ExpectedPasswordHash: &account.PasswordHash,
	})
	if errors.Is(err, store.ErrUserPasswordChanged) {
		return nil, connect.NewError(connect.CodeAborted, errors.New("账号状态已变更，请重新登录后再试"))
	}
	if err != nil {
		return emptyResponse(err)
	}
	s.api.revokePasswordSessions(context.WithoutCancel(ctx), account.ID, currentRefreshTokenID(ctx, s.api.Secret))
	return emptyResponse(nil)
}
