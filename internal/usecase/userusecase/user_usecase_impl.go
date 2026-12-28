package userusecase

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/Hidayathamir/golang-clean-architecture/internal/converter"
	"github.com/Hidayathamir/golang-clean-architecture/internal/dto"
	"github.com/Hidayathamir/golang-clean-architecture/internal/entity"
	"github.com/Hidayathamir/golang-clean-architecture/internal/outbound/repository"
	"github.com/Hidayathamir/golang-clean-architecture/pkg/constant/column"
	"github.com/Hidayathamir/golang-clean-architecture/pkg/constant/s3key"
	"github.com/Hidayathamir/golang-clean-architecture/pkg/ctx/ctxtx"
	"github.com/Hidayathamir/golang-clean-architecture/pkg/ctx/ctxuserauth"
	"github.com/Hidayathamir/golang-clean-architecture/pkg/errkit"
	"github.com/Hidayathamir/golang-clean-architecture/pkg/logkit"
	"github.com/Hidayathamir/golang-clean-architecture/pkg/mention"
	"github.com/Hidayathamir/golang-clean-architecture/pkg/validatorkit"
	"github.com/golang-jwt/jwt/v5"
	"golang.org/x/crypto/bcrypt"
	"gorm.io/gorm"
)

func (u *UserUsecaseImpl) BatchUpdateUserFollowStats(ctx context.Context, req dto.BatchUpdateUserFollowStatsRequest) error {
	err := validatorkit.Validate.Struct(&req)
	if err != nil {
		err = errkit.SetCode(err, http.StatusBadRequest)
		return errkit.AddFuncName(err, "userusecase.(*UserUsecaseImpl).BatchUpdateUserFollowStats")
	}

	for _, v := range req.UserIncreaseFollowerFollowingCountList {
		err = u.reconcileFollowStats(ctx, v)
		if err != nil {
			logkit.Logger.WithContext(ctx).WithError(err).WithField("v", v).Warn()
			return errkit.AddFuncName(err, "userusecase.(*UserUsecaseImpl).BatchUpdateUserFollowStats")
		}
	}

	return nil
}

func (u *UserUsecaseImpl) reconcileFollowStats(ctx context.Context, v dto.UserIncreaseFollowerFollowingCount) error {
	if !v.HasFollowerCount() && !v.HasFollowingCount() {
		logkit.Logger.WithContext(ctx).WithField("v", v).Warn("no follower count or following count to reconcile")
		return nil
	}

	var err error
	switch {
	case v.HasFollowerCount() && v.HasFollowingCount():
		err = u.UserStatRepository.IncrementFollowerCountAndFollowingCountByID(ctx, ctxtx.DB(ctx, u.DB), v.UserID, 0, 0)
	case v.HasFollowerCount():
		err = u.UserStatRepository.IncrementFollowerCountByID(ctx, ctxtx.DB(ctx, u.DB), v.UserID, 0)
	default:
		err = u.UserStatRepository.IncrementFollowingCountByID(ctx, ctxtx.DB(ctx, u.DB), v.UserID, 0)
	}
	if err != nil {
		return errkit.AddFuncName(err, "userusecase.(*UserUsecaseImpl).reconcileFollowStats")
	}

	return nil
}

const verificationTokenTTL = 24 * time.Hour

// registerConflictMessage is deliberately blind to which unique constraint
// collided: a caller that can tell "username taken" from "email taken" from a
// plain success turns registration into a free account-existence oracle.
const registerConflictMessage = "registration conflict"

func (u *UserUsecaseImpl) Create(ctx context.Context, req dto.RegisterUserRequest) (dto.UserResponse, error) {
	err := validatorkit.Validate.Struct(&req)
	if err != nil {
		err = errkit.SetCode(err, http.StatusBadRequest)
		return dto.UserResponse{}, errkit.AddFuncName(err, "userusecase.(*UserUsecaseImpl).Create")
	}
	if !mention.ValidHandle(req.Username) {
		err := errkit.SetCode(errors.New("invalid username"), http.StatusBadRequest)
		return dto.UserResponse{}, errkit.AddFuncName(err, "userusecase.(*UserUsecaseImpl).Create")
	}

	password, err := hashPassword(req.Password)
	if err != nil {
		return dto.UserResponse{}, errkit.AddFuncName(err, "userusecase.(*UserUsecaseImpl).Create")
	}

	token, err := generateVerificationToken()
	if err != nil {
		return dto.UserResponse{}, errkit.AddFuncName(err, "userusecase.(*UserUsecaseImpl).Create")
	}

	user := entity.User{}
	converter.DtoRegisterUserRequestToEntityUser(req, &user, string(password))
	sentAt := time.Now()
	expiresAt := sentAt.Add(verificationTokenTTL)
	user.VerificationSentAt = &sentAt
	user.VerificationToken = token
	user.VerificationTokenExpiresAt = &expiresAt

	err = u.DB.Transaction(func(tx *gorm.DB) error {
		err := u.UserRepository.Create(ctx, tx, &user)
		if err != nil {
			return errkit.AddFuncName(err, "userusecase.(*UserUsecaseImpl).Create")
		}

		event := dto.EmailVerificationEvent{
			UserID: user.ID,
			Email:  user.Email,
			Name:   user.Name,
			Token:  user.VerificationToken,
		}
		err = u.EmailProducer.SendVerificationEmail(ctx, tx, &event)
		if err != nil {
			return errkit.AddFuncName(err, "userusecase.(*UserUsecaseImpl).Create")
		}
		return nil
	})
	if err != nil {
		if errors.Is(err, gorm.ErrDuplicatedKey) {
			err = newRegisterConflictError()
		}
		return dto.UserResponse{}, errkit.AddFuncName(err, "userusecase.(*UserUsecaseImpl).Create")
	}

	res := dto.UserResponse{}
	converter.EntityUserToDtoUserResponse(user, &res)

	return res, nil
}

// hashPassword rejects a password over the 72 bytes that bcrypt can use. The
// length check on the request counts characters, not bytes.
func hashPassword(password string) ([]byte, error) {
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if errors.Is(err, bcrypt.ErrPasswordTooLong) {
		err = errkit.SetMessage(errkit.SetCode(err, http.StatusBadRequest), "password must be at most 72 bytes")
	}
	if err != nil {
		return nil, errkit.AddFuncName(err, "userusecase.hashPassword")
	}
	return hash, nil
}

// generateVerificationToken returns a 32-byte random token, hex encoded. The
// value is unguessable and short enough to travel in a URL.
func generateVerificationToken() (string, error) {
	buf := make([]byte, 32)
	_, err := rand.Read(buf)
	if err != nil {
		return "", errkit.AddFuncName(err, "userusecase.generateVerificationToken")
	}
	return hex.EncodeToString(buf), nil
}

// newRegisterConflictError builds the single conflict response used for both a
// taken username and a taken email. It carries neither the driver message nor
// the constraint name, so the two cases are indistinguishable to the caller.
func newRegisterConflictError() error {
	return errkit.WrapE(
		errors.New(registerConflictMessage),
		&errkit.HTTPError{HTTPCode: http.StatusConflict, Message: registerConflictMessage},
	)
}

func (u *UserUsecaseImpl) Current(ctx context.Context, req dto.GetUserRequest) (dto.UserResponse, error) {
	err := validatorkit.Validate.Struct(&req)
	if err != nil {
		err = errkit.SetCode(err, http.StatusBadRequest)
		return dto.UserResponse{}, errkit.AddFuncName(err, "userusecase.(*UserUsecaseImpl).Current")
	}

	cachedUserAuth, err := u.UserCache.Get(ctx, req.ID)
	if err == nil && cachedUserAuth != nil {
		res := dto.UserResponse{}
		converter.DtoUserAuthToDtoUserResponse(*cachedUserAuth, &res)

		err = u.MediaUsecase.SignAvatarURLs(ctx, dto.AvatarURLList{{UserID: res.ID, URL: &res.AvatarURL}})
		if err != nil {
			return dto.UserResponse{}, errkit.AddFuncName(err, "userusecase.(*UserUsecaseImpl).Current")
		}
		return res, nil
	}

	user := entity.User{}
	err = u.UserRepository.FindByID(ctx, u.DB, &user, req.ID)
	if err != nil {
		return dto.UserResponse{}, errkit.AddFuncName(err, "userusecase.(*UserUsecaseImpl).Current")
	}

	userAuth := dto.UserAuth{}
	converter.EntityUserToDtoUserAuth(user, &userAuth)

	err = u.UserCache.Set(ctx, &userAuth)
	logkit.LogIfErr(err)

	res := dto.UserResponse{}
	converter.EntityUserToDtoUserResponse(user, &res)

	err = u.MediaUsecase.SignAvatarURLs(ctx, dto.AvatarURLList{{UserID: res.ID, URL: &res.AvatarURL}})
	if err != nil {
		return dto.UserResponse{}, errkit.AddFuncName(err, "userusecase.(*UserUsecaseImpl).Current")
	}

	return res, nil
}

func (u *UserUsecaseImpl) Follow(ctx context.Context, req dto.FollowUserRequest) error {
	err := validatorkit.Validate.Struct(&req)
	if err != nil {
		err = errkit.SetCode(err, http.StatusBadRequest)
		return errkit.AddFuncName(err, "userusecase.(*UserUsecaseImpl).Follow")
	}

	userAuth := ctxuserauth.Get(ctx)

	if req.FollowingID <= 0 {
		err := errors.New("following id is required")
		err = errkit.SetCode(err, http.StatusBadRequest)
		return errkit.AddFuncName(err, "userusecase.(*UserUsecaseImpl).Follow")
	}
	if req.FollowingID == userAuth.ID {
		err := errors.New("cannot follow yourself")
		err = errkit.SetCode(err, http.StatusBadRequest)
		return errkit.AddFuncName(err, "userusecase.(*UserUsecaseImpl).Follow")
	}

	followingUser := entity.User{}
	err = u.UserRepository.FindByID(ctx, u.DB, &followingUser, req.FollowingID)
	if err != nil {
		return errkit.AddFuncName(err, "userusecase.(*UserUsecaseImpl).Follow")
	}

	follow := entity.Follow{}
	converter.DtoFollowUserRequestToEntityFollow(ctx, req, &follow)

	event := dto.UserFollowedEvent{}
	converter.EntityFollowToDtoUserFollowedEvent(follow, &event)

	err = u.DB.Transaction(func(tx *gorm.DB) error {
		err := u.FollowRepository.Create(ctx, tx, &follow)
		if errors.Is(err, repository.ErrAlreadyExists) {
			return nil
		}
		if err != nil {
			return errkit.AddFuncName(err, "userusecase.(*UserUsecaseImpl).Follow")
		}

		err = u.UserProducer.SendUserFollowed(ctx, tx, &event)
		if err != nil {
			return errkit.AddFuncName(err, "userusecase.(*UserUsecaseImpl).Follow")
		}

		return nil
	})
	if err != nil {
		return err
	}

	return nil
}

func (u *UserUsecaseImpl) GetFollowers(ctx context.Context, req dto.FollowersRequest) (dto.FollowersResponse, error) {
	cursor, hasCursor, err := req.Page.DecodeCursor()
	if err != nil {
		err = errkit.SetCode(err, http.StatusBadRequest)
		return dto.FollowersResponse{}, errkit.AddFuncName(err, "userusecase.(*UserUsecaseImpl).GetFollowers")
	}

	var cursorCreatedAt time.Time
	var cursorID int64
	if hasCursor {
		cursorCreatedAt = cursor.CreatedAt
		cursorID = cursor.ID
	}

	limit := req.Page.NormalizedLimit()

	followList := entity.FollowList{}
	err = u.FollowRepository.FindFollowersByFollowingID(ctx, u.DB, &followList, req.UserID, cursorCreatedAt, cursorID, limit+1)
	if err != nil {
		return dto.FollowersResponse{}, errkit.AddFuncName(err, "userusecase.(*UserUsecaseImpl).GetFollowers")
	}

	hasMore := len(followList) > limit
	if hasMore {
		followList = followList[:limit]
	}

	var lastCreatedAt time.Time
	var lastID int64
	if len(followList) > 0 {
		last := followList[len(followList)-1]
		lastCreatedAt = last.CreatedAt
		lastID = last.ID
	}

	followerIDs := make([]int64, 0, len(followList))
	for _, follow := range followList {
		followerIDs = append(followerIDs, follow.FollowerID)
	}

	userList := entity.UserList{}
	if len(followerIDs) > 0 {
		err = u.UserRepository.FindByIDs(ctx, u.DB, &userList, followerIDs)
		if err != nil {
			return dto.FollowersResponse{}, errkit.AddFuncName(err, "userusecase.(*UserUsecaseImpl).GetFollowers")
		}
	}

	userByID := make(map[int64]entity.User, len(userList))
	for _, user := range userList {
		userByID[user.ID] = user
	}
	ordered := entity.UserList{}
	for _, id := range followerIDs {
		if user, ok := userByID[id]; ok {
			ordered = append(ordered, user)
		}
	}

	res := dto.PublicUserResponseList{}
	converter.EntityUserListToDtoPublicUserResponseList(ordered, &res)

	return dto.PageFrom(res, hasMore, lastCreatedAt, lastID), nil
}

func (u *UserUsecaseImpl) GetFollowings(ctx context.Context, req dto.FollowingsRequest) (dto.FollowingsResponse, error) {
	cursor, hasCursor, err := req.Page.DecodeCursor()
	if err != nil {
		err = errkit.SetCode(err, http.StatusBadRequest)
		return dto.FollowingsResponse{}, errkit.AddFuncName(err, "userusecase.(*UserUsecaseImpl).GetFollowings")
	}

	var cursorCreatedAt time.Time
	var cursorID int64
	if hasCursor {
		cursorCreatedAt = cursor.CreatedAt
		cursorID = cursor.ID
	}

	limit := req.Page.NormalizedLimit()

	followList := entity.FollowList{}
	err = u.FollowRepository.FindFollowingsByFollowerID(ctx, u.DB, &followList, req.UserID, cursorCreatedAt, cursorID, limit+1)
	if err != nil {
		return dto.FollowingsResponse{}, errkit.AddFuncName(err, "userusecase.(*UserUsecaseImpl).GetFollowings")
	}

	hasMore := len(followList) > limit
	if hasMore {
		followList = followList[:limit]
	}

	var lastCreatedAt time.Time
	var lastID int64
	if len(followList) > 0 {
		last := followList[len(followList)-1]
		lastCreatedAt = last.CreatedAt
		lastID = last.ID
	}

	followingIDs := make([]int64, 0, len(followList))
	for _, follow := range followList {
		followingIDs = append(followingIDs, follow.FollowingID)
	}

	userList := entity.UserList{}
	if len(followingIDs) > 0 {
		err = u.UserRepository.FindByIDs(ctx, u.DB, &userList, followingIDs)
		if err != nil {
			return dto.FollowingsResponse{}, errkit.AddFuncName(err, "userusecase.(*UserUsecaseImpl).GetFollowings")
		}
	}

	userByID := make(map[int64]entity.User, len(userList))
	for _, user := range userList {
		userByID[user.ID] = user
	}
	ordered := entity.UserList{}
	for _, id := range followingIDs {
		if user, ok := userByID[id]; ok {
			ordered = append(ordered, user)
		}
	}

	res := dto.PublicUserResponseList{}
	converter.EntityUserListToDtoPublicUserResponseList(ordered, &res)

	return dto.PageFrom(res, hasMore, lastCreatedAt, lastID), nil
}

func (u *UserUsecaseImpl) GetProfile(ctx context.Context, req dto.GetProfileRequest) (dto.ProfileResponse, error) {
	err := validatorkit.Validate.Struct(&req)
	if err != nil {
		err = errkit.SetCode(err, http.StatusBadRequest)
		return dto.ProfileResponse{}, errkit.AddFuncName(err, "userusecase.(*UserUsecaseImpl).GetProfile")
	}

	user := entity.User{}
	err = u.UserRepository.FindByID(ctx, u.DB, &user, req.ID)
	if err != nil {
		return dto.ProfileResponse{}, errkit.AddFuncName(err, "userusecase.(*UserUsecaseImpl).GetProfile")
	}

	userStat := entity.UserStat{}
	err = u.UserStatRepository.FindByUserID(ctx, u.DB, &userStat, req.ID)
	if err != nil {
		return dto.ProfileResponse{}, errkit.AddFuncName(err, "userusecase.(*UserUsecaseImpl).GetProfile")
	}

	res := dto.ProfileResponse{}
	converter.EntityUserAndUserStatToDtoProfileResponse(user, userStat, &res)

	err = u.MediaUsecase.SignAvatarURLs(ctx, dto.AvatarURLList{{UserID: res.ID, URL: &res.AvatarURL}})
	if err != nil {
		return dto.ProfileResponse{}, errkit.AddFuncName(err, "userusecase.(*UserUsecaseImpl).GetProfile")
	}

	return res, nil
}

type accessTokenClaims struct {
	Ver int64 `json:"ver"`
	jwt.RegisteredClaims
}

func (u *UserUsecaseImpl) signAccessToken(_ context.Context, user entity.User) (string, error) {
	secret := u.Config.GetAuthJWTSecret()
	if secret == "" {
		err := fmt.Errorf("jwt secret is not configured")
		err = errkit.SetCode(err, http.StatusInternalServerError)
		return "", errkit.AddFuncName(err, "userusecase.(*UserUsecaseImpl).signAccessToken")
	}

	expireSeconds := u.Config.GetAuthJWTExpireSeconds()
	if expireSeconds <= 0 {
		err := fmt.Errorf("jwt expire seconds must be greater than zero")
		err = errkit.SetCode(err, http.StatusInternalServerError)
		return "", errkit.AddFuncName(err, "userusecase.(*UserUsecaseImpl).signAccessToken")
	}

	issuer := strings.TrimSpace(u.Config.GetAuthJWTIssuer())
	if issuer == "" {
		err := fmt.Errorf("jwt issuer is not configured")
		err = errkit.SetCode(err, http.StatusInternalServerError)
		return "", errkit.AddFuncName(err, "userusecase.(*UserUsecaseImpl).signAccessToken")
	}
	now := time.Now()
	claims := accessTokenClaims{
		Ver: user.TokenVersion,
		RegisteredClaims: jwt.RegisteredClaims{
			Subject:   strconv.FormatInt(user.ID, 10),
			Issuer:    issuer,
			IssuedAt:  jwt.NewNumericDate(now),
			ExpiresAt: jwt.NewNumericDate(now.Add(time.Duration(expireSeconds) * time.Second)),
		},
	}

	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	tokenString, err := token.SignedString([]byte(secret))
	if err != nil {
		err = errkit.SetCode(err, http.StatusInternalServerError)
		return "", errkit.AddFuncName(err, "userusecase.(*UserUsecaseImpl).signAccessToken")
	}

	return tokenString, nil
}

func (u *UserUsecaseImpl) parseAccessToken(_ context.Context, tokenString string) (int64, int64, time.Time, error) {
	if tokenString == "" {
		err := fmt.Errorf("token is empty")
		err = errkit.SetCode(err, http.StatusUnauthorized)
		return 0, 0, time.Time{}, errkit.AddFuncName(err, "userusecase.(*UserUsecaseImpl).parseAccessToken")
	}
	secret := u.Config.GetAuthJWTSecret()
	if secret == "" {
		err := fmt.Errorf("jwt secret is not configured")
		err = errkit.SetCode(err, http.StatusInternalServerError)
		return 0, 0, time.Time{}, errkit.AddFuncName(err, "userusecase.(*UserUsecaseImpl).parseAccessToken")
	}
	claims := &accessTokenClaims{}
	issuer := strings.TrimSpace(u.Config.GetAuthJWTIssuer())
	if issuer == "" {
		err := fmt.Errorf("jwt issuer is not configured")
		err = errkit.SetCode(err, http.StatusInternalServerError)
		return 0, 0, time.Time{}, errkit.AddFuncName(err, "userusecase.(*UserUsecaseImpl).parseAccessToken")
	}
	token, err := jwt.ParseWithClaims(tokenString, claims, func(t *jwt.Token) (any, error) {
		if t.Method.Alg() != jwt.SigningMethodHS256.Alg() {
			return nil, fmt.Errorf("unexpected signing method")
		}
		return []byte(secret), nil
	}, jwt.WithValidMethods([]string{jwt.SigningMethodHS256.Alg()}), jwt.WithIssuer(issuer), jwt.WithExpirationRequired(), jwt.WithIssuedAt())
	if err != nil {
		err = errkit.SetCode(err, http.StatusUnauthorized)
		return 0, 0, time.Time{}, errkit.AddFuncName(err, "userusecase.(*UserUsecaseImpl).parseAccessToken")
	}
	if !token.Valid {
		err := fmt.Errorf("token is invalid")
		err = errkit.SetCode(err, http.StatusUnauthorized)
		return 0, 0, time.Time{}, errkit.AddFuncName(err, "userusecase.(*UserUsecaseImpl).parseAccessToken")
	}
	if claims.Subject == "" || claims.ExpiresAt == nil {
		err := fmt.Errorf("token subject is empty")
		err = errkit.SetCode(err, http.StatusUnauthorized)
		return 0, 0, time.Time{}, errkit.AddFuncName(err, "userusecase.(*UserUsecaseImpl).parseAccessToken")
	}
	userID, err := strconv.ParseInt(claims.Subject, 10, 64)
	if err != nil || userID <= 0 {
		err := fmt.Errorf("token subject is invalid")
		err = errkit.SetCode(err, http.StatusUnauthorized)
		return 0, 0, time.Time{}, errkit.AddFuncName(err, "userusecase.(*UserUsecaseImpl).parseAccessToken")
	}
	return userID, claims.Ver, claims.ExpiresAt.Time, nil
}

// dummyPasswordHash is compared against when the username does not exist, so a
// miss costs the same as a wrong password. Without it, response time reveals
// which usernames are registered.
var dummyPasswordHash = func() []byte {
	hash, err := bcrypt.GenerateFromPassword([]byte("timing-equalizer-not-a-real-password"), bcrypt.DefaultCost)
	if err != nil {
		panic(err)
	}
	return hash
}()

func (u *UserUsecaseImpl) Login(ctx context.Context, req dto.LoginUserRequest) (dto.UserLoginResponse, error) {
	err := validatorkit.Validate.Struct(&req)
	if err != nil {
		err = errkit.SetCode(err, http.StatusBadRequest)
		return dto.UserLoginResponse{}, errkit.AddFuncName(err, "userusecase.(*UserUsecaseImpl).Login")
	}

	user := entity.User{}
	err = u.UserRepository.FindByUsername(ctx, u.DB, &user, req.Username)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			_ = bcrypt.CompareHashAndPassword(dummyPasswordHash, []byte(req.Password))
			err = errkit.SetMessage(errkit.SetCode(errors.New("invalid credentials"), http.StatusUnauthorized), "invalid credentials")
			return dto.UserLoginResponse{}, errkit.AddFuncName(err, "userusecase.(*UserUsecaseImpl).Login")
		}
		return dto.UserLoginResponse{}, errkit.AddFuncName(err, "userusecase.(*UserUsecaseImpl).Login")
	}

	err = user.ValidatePassword(req.Password)
	if err != nil {
		err = errkit.SetMessage(errkit.SetCode(errors.New("invalid credentials"), http.StatusUnauthorized), "invalid credentials")
		return dto.UserLoginResponse{}, errkit.AddFuncName(err, "userusecase.(*UserUsecaseImpl).Login")
	}

	if u.Config.GetAuthEnforceEmailVerification() && !user.IsEmailVerified() {
		err := errors.New("email is not verified")
		err = errkit.SetMessage(errkit.SetCode(err, http.StatusForbidden), "email is not verified")
		return dto.UserLoginResponse{}, errkit.AddFuncName(err, "userusecase.(*UserUsecaseImpl).Login")
	}

	token, err := u.signAccessToken(ctx, user)
	if err != nil {
		return dto.UserLoginResponse{}, errkit.AddFuncName(err, "userusecase.(*UserUsecaseImpl).Login")
	}

	res := dto.UserLoginResponse{}
	converter.EntityUserToDtoUserLoginResponse(user, &res)

	err = u.MediaUsecase.SignAvatarURLs(ctx, dto.AvatarURLList{{UserID: res.ID, URL: &res.AvatarURL}})
	if err != nil {
		return dto.UserLoginResponse{}, errkit.AddFuncName(err, "userusecase.(*UserUsecaseImpl).Login")
	}
	res.Token = token

	return res, nil
}

func (u *UserUsecaseImpl) NotifyUserBeingFollowed(ctx context.Context, req dto.NotifyUserBeingFollowedRequest) error {
	err := validatorkit.Validate.Struct(&req)
	if err != nil {
		err = errkit.SetCode(err, http.StatusBadRequest)
		return errkit.AddFuncName(err, "userusecase.(*UserUsecaseImpl).NotifyUserBeingFollowed")
	}
	if req.Count < 0 {
		// The reason a negative count is skipped is because it withdraws an earlier action, which only changes the counters.
		return nil
	}
	notifReq := dto.NotifyRequest{
		UserID:  req.FollowingID,
		ActorID: req.FollowerID,
		Type:    entity.NotificationTypeFollow,
	}
	err = u.NotifUsecase.Notify(ctx, notifReq)
	if err != nil {
		return errkit.AddFuncName(err, "userusecase.(*UserUsecaseImpl).NotifyUserBeingFollowed")
	}
	return nil
}

// SendEmailVerification is the Kafka consumer entry point for the
// email.verification topic. It maps the event to a sender request; the actual
// provider call lives behind the outbound email.UserEmailSender interface.
func (u *UserUsecaseImpl) SendEmailVerification(ctx context.Context, req dto.EmailVerificationEvent) error {
	err := validatorkit.Validate.Struct(&req)
	if err != nil {
		// The reason this is permanent is because the same invalid event fails again on every retry.
		err = errkit.WrapNonRetryable(errkit.SetCode(err, http.StatusBadRequest))
		return errkit.AddFuncName(err, "userusecase.(*UserUsecaseImpl).SendEmailVerification")
	}

	sendReq := dto.SendVerificationEmailRequest{}
	converter.DtoEmailVerificationEventToDtoSendVerificationEmailRequest(req, &sendReq)

	err = u.EmailSender.SendVerificationEmail(ctx, sendReq)
	if err != nil {
		return errkit.AddFuncName(err, "userusecase.(*UserUsecaseImpl).SendEmailVerification")
	}

	return nil
}

func (u *UserUsecaseImpl) Unfollow(ctx context.Context, req dto.UnfollowUserRequest) error {
	err := validatorkit.Validate.Struct(&req)
	if err != nil {
		err = errkit.SetCode(err, http.StatusBadRequest)
		return errkit.AddFuncName(err, "userusecase.(*UserUsecaseImpl).Unfollow")
	}

	userAuth := ctxuserauth.Get(ctx)

	event := dto.UserFollowedEvent{
		FollowerID:  userAuth.ID,
		FollowingID: req.FollowingID,
	}

	err = u.DB.Transaction(func(tx *gorm.DB) error {
		deleted, err := u.FollowRepository.DeleteByFollowerIDAndFollowingID(ctx, tx, userAuth.ID, req.FollowingID)
		if err != nil {
			return errkit.AddFuncName(err, "userusecase.(*UserUsecaseImpl).Unfollow")
		}
		if deleted == 0 {
			err := errors.New("follow not found")
			err = errkit.SetCode(err, http.StatusNotFound)
			return errkit.AddFuncName(err, "userusecase.(*UserUsecaseImpl).Unfollow")
		}

		event.Count = -int(deleted)

		err = u.UserProducer.SendUserFollowed(ctx, tx, &event)
		if err != nil {
			return errkit.AddFuncName(err, "userusecase.(*UserUsecaseImpl).Unfollow")
		}

		return nil
	})
	if err != nil {
		return err
	}

	return nil
}

func (u *UserUsecaseImpl) Update(ctx context.Context, req dto.UpdateUserRequest) (dto.UserResponse, error) {
	err := validatorkit.Validate.Struct(&req)
	if err != nil {
		err = errkit.SetCode(err, http.StatusBadRequest)
		return dto.UserResponse{}, errkit.AddFuncName(err, "userusecase.(*UserUsecaseImpl).Update")
	}

	if req.AvatarURL != nil && *req.AvatarURL != "" {
		parsed, parseErr := url.Parse(*req.AvatarURL)
		if parseErr != nil || parsed.Host == "" || (parsed.Scheme != "http" && parsed.Scheme != "https") {
			err := errors.New("avatar_url must be an absolute http(s) URL")
			err = errkit.SetMessage(errkit.SetCode(err, http.StatusBadRequest), "avatar_url must be an absolute http(s) URL")
			return dto.UserResponse{}, errkit.AddFuncName(err, "userusecase.(*UserUsecaseImpl).Update")
		}
	}

	user := entity.User{}
	err = u.UserRepository.FindByID(ctx, u.DB, &user, req.ID)
	if err != nil {
		return dto.UserResponse{}, errkit.AddFuncName(err, "userusecase.(*UserUsecaseImpl).Update")
	}

	// The reason an unchanged avatar is accepted is because clients that edit a name or bio send the stored profile back.
	if req.AvatarURL != nil && *req.AvatarURL != "" && *req.AvatarURL != user.AvatarURL {
		stored, err := u.MediaUsecase.StoredAvatarURL(ctx, req.ID, *req.AvatarURL)
		if err != nil {
			return dto.UserResponse{}, errkit.AddFuncName(err, "userusecase.(*UserUsecaseImpl).Update")
		}
		req.AvatarURL = &stored
	}
	if req.AvatarURL != nil && *req.AvatarURL == user.AvatarURL {
		// The reason an unchanged avatar is not written is because it would undo an avatar change that another edit makes at the same time.
		req.AvatarURL = nil
	}

	previousAvatar := user.AvatarURL
	var password string
	fields := make([]string, 0, 5)
	if req.Name != "" {
		fields = append(fields, column.Name.Str())
	}
	if req.AvatarURL != nil {
		fields = append(fields, column.AvatarURL.Str())
		// The reason the old avatar is expected is because two edits at once would otherwise lose track of the file that the first one stored.
		user.ExpectedAvatarURL = &previousAvatar
	}
	if req.Bio != nil {
		fields = append(fields, column.Bio.Str())
	}
	if req.Password != "" {
		if req.CurrentPassword == "" {
			err := errors.New("current password is required to change password")
			err = errkit.SetMessage(errkit.SetCode(err, http.StatusBadRequest), "current password is required")
			return dto.UserResponse{}, errkit.AddFuncName(err, "userusecase.(*UserUsecaseImpl).Update")
		}

		if err := user.ValidatePassword(req.CurrentPassword); err != nil {
			err = errkit.SetMessage(errkit.SetCode(errors.New("invalid current password"), http.StatusUnauthorized), "invalid current password")
			return dto.UserResponse{}, errkit.AddFuncName(err, "userusecase.(*UserUsecaseImpl).Update")
		}

		hashedPassword, err := hashPassword(req.Password)
		if err != nil {
			return dto.UserResponse{}, errkit.AddFuncName(err, "userusecase.(*UserUsecaseImpl).Update")
		}
		password = string(hashedPassword)
		expected := user.TokenVersion
		user.ExpectedTokenVersion = &expected
		user.TokenVersion++
		fields = append(fields, column.Password.Str(), column.TokenVersion.Str())
	}

	converter.DtoUpdateUserRequestToEntityUser(req, &user, password)
	user.UpdateFields = fields

	replaced := req.AvatarURL != nil &&
		s3key.OwnedBy(s3key.KeyFromImageURL(u.Config.GetAWSEndpoints(), previousAvatar), user.ID)
	if replaced {
		err = u.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
			err := u.UserRepository.Update(ctx, tx, &user)
			if err != nil {
				return errkit.AddFuncName(err, "userusecase.(*UserUsecaseImpl).Update")
			}
			// The reason the id is negative is because an avatar has no post in the search index; cleanup keeps the file while anything still uses it.
			err = u.ImageProducer.SendImageDeleted(ctx, tx, &dto.ImageDeletedEvent{ID: -user.ID, URL: previousAvatar})
			if err != nil {
				return errkit.AddFuncName(err, "userusecase.(*UserUsecaseImpl).Update")
			}
			return nil
		})
	} else {
		err = u.UserRepository.Update(ctx, u.DB, &user)
	}
	if err != nil {
		return dto.UserResponse{}, errkit.AddFuncName(err, "userusecase.(*UserUsecaseImpl).Update")
	}

	err = u.UserCache.Delete(ctx, req.ID)
	logkit.LogIfErr(err)

	res := dto.UserResponse{}
	converter.EntityUserToDtoUserResponse(user, &res)

	err = u.MediaUsecase.SignAvatarURLs(ctx, dto.AvatarURLList{{UserID: res.ID, URL: &res.AvatarURL}})
	if err != nil {
		return dto.UserResponse{}, errkit.AddFuncName(err, "userusecase.(*UserUsecaseImpl).Update")
	}

	return res, nil
}

func (u *UserUsecaseImpl) Verify(ctx context.Context, req dto.VerifyUserRequest) (dto.UserAuth, error) {
	err := validatorkit.Validate.Struct(&req)
	if err != nil {
		err = errkit.SetCode(err, http.StatusBadRequest)
		return dto.UserAuth{}, errkit.AddFuncName(err, "userusecase.(*UserUsecaseImpl).Verify")
	}

	userID, tokenVersion, tokenExpiry, err := u.parseAccessToken(ctx, req.Token)
	if err != nil {
		return dto.UserAuth{}, errkit.AddFuncName(err, "userusecase.(*UserUsecaseImpl).Verify")
	}

	userAuth := dto.UserAuth{}
	_, cacheErr := u.UserCache.Get(ctx, userID)
	if cacheErr != nil {
		err := errors.New("authorization cache unavailable")
		err = errkit.SetCode(err, http.StatusServiceUnavailable)
		return dto.UserAuth{}, errkit.AddFuncName(err, "userusecase.(*UserUsecaseImpl).Verify")
	}
	user := entity.User{}
	err = u.UserRepository.FindByID(ctx, u.DB, &user, userID)
	if err != nil {
		if errkit.GetHTTPError(err).HTTPCode == http.StatusNotFound {
			err = errkit.SetCode(errors.New("user no longer exists"), http.StatusUnauthorized)
		}
		return dto.UserAuth{}, errkit.AddFuncName(err, "userusecase.(*UserUsecaseImpl).Verify")
	}
	converter.EntityUserToDtoUserAuth(user, &userAuth)

	if userAuth.DeletedAt.Valid {
		err := errors.New("user is deleted")
		err = errkit.SetCode(err, http.StatusUnauthorized)
		return dto.UserAuth{}, errkit.AddFuncName(err, "userusecase.(*UserUsecaseImpl).Verify")
	}
	if userAuth.TokenVersion != tokenVersion {
		err := errors.New("token has been revoked")
		err = errkit.SetCode(err, http.StatusUnauthorized)
		return dto.UserAuth{}, errkit.AddFuncName(err, "userusecase.(*UserUsecaseImpl).Verify")
	}

	if u.Config.GetAuthEnforceEmailVerification() && !user.IsEmailVerified() {
		err := errors.New("email is not verified")
		err = errkit.SetMessage(errkit.SetCode(err, http.StatusForbidden), "email is not verified")
		return dto.UserAuth{}, errkit.AddFuncName(err, "userusecase.(*UserUsecaseImpl).Verify")
	}
	cached := userAuth
	if err := u.UserCache.Set(ctx, &cached); err != nil {
		err = errkit.SetCode(err, http.StatusServiceUnavailable)
		return dto.UserAuth{}, errkit.AddFuncName(err, "userusecase.(*UserUsecaseImpl).Verify")
	}
	userAuth.ExpiresAt = tokenExpiry
	return userAuth, nil
}

func (u *UserUsecaseImpl) ResendVerification(ctx context.Context, req dto.ResendVerificationRequest) error {
	const site = "userusecase.(*UserUsecaseImpl).ResendVerification"
	if err := validatorkit.Validate.Struct(&req); err != nil {
		return errkit.AddFuncName(errkit.SetCode(err, http.StatusBadRequest), site)
	}
	if !u.Config.GetKafkaProducerEnabled() {
		return errkit.AddFuncName(errkit.SetCode(errors.New("email delivery disabled"), http.StatusServiceUnavailable), site)
	}
	err := u.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var user entity.User
		err := u.UserRepository.FindByEmailForUpdate(ctx, tx, &user, req.Email)
		if err != nil {
			if errkit.GetHTTPError(err).HTTPCode == http.StatusNotFound {
				return nil
			}
			return errkit.AddFuncName(err, site)
		}
		now := time.Now()
		if user.IsEmailVerified() || (user.VerificationSentAt != nil && user.VerificationSentAt.After(now.Add(-time.Minute))) {
			return nil
		}
		user.VerificationSentAt = &now
		user.UpdateFields = []string{column.VerificationSentAt.Str()}
		// The reason we reuse a valid link is because an anonymous caller could repeatedly invalidate the recipient's email.
		if user.VerificationToken == "" || user.VerificationTokenExpiresAt == nil || !user.VerificationTokenExpiresAt.After(now) {
			token, err := generateVerificationToken()
			if err != nil {
				return errkit.AddFuncName(err, site)
			}
			expires := now.Add(verificationTokenTTL)
			user.VerificationToken = token
			user.VerificationTokenExpiresAt = &expires
			user.UpdateFields = append(user.UpdateFields, column.VerificationToken.Str(), column.VerificationTokenExpiresAt.Str())
		}
		if err := u.UserRepository.Update(ctx, tx, &user); err != nil {
			return errkit.AddFuncName(err, site)
		}
		event := dto.EmailVerificationEvent{UserID: user.ID, Email: user.Email, Name: user.Name, Token: user.VerificationToken}
		if err := u.EmailProducer.SendVerificationEmail(ctx, tx, &event); err != nil {
			return errkit.AddFuncName(err, site)
		}
		return nil
	})
	if err != nil {
		return errkit.AddFuncName(err, site)
	}
	return nil
}

func (u *UserUsecaseImpl) VerifyEmail(ctx context.Context, req dto.VerifyEmailRequest) error {
	err := validatorkit.Validate.Struct(&req)
	if err != nil {
		err = errkit.SetCode(err, http.StatusBadRequest)
		return errkit.AddFuncName(err, "userusecase.(*UserUsecaseImpl).VerifyEmail")
	}

	user := entity.User{}
	err = u.UserRepository.FindByVerificationToken(ctx, u.DB, &user, req.Token)
	if err != nil {
		return errkit.AddFuncName(err, "userusecase.(*UserUsecaseImpl).VerifyEmail")
	}

	if user.IsEmailVerified() {
		return nil
	}

	if user.VerificationTokenExpiresAt == nil || user.VerificationTokenExpiresAt.Before(time.Now()) {
		err := errors.New("verification link is expired or invalid")
		err = errkit.SetCode(err, http.StatusBadRequest)
		return errkit.AddFuncName(err, "userusecase.(*UserUsecaseImpl).VerifyEmail")
	}

	now := time.Now()
	user.EmailVerifiedAt = &now
	user.ExpectedVerificationToken = &req.Token
	user.UpdateFields = []string{column.EmailVerifiedAt.Str()}
	err = u.UserRepository.Update(ctx, u.DB, &user)
	if err != nil {
		return errkit.AddFuncName(err, "userusecase.(*UserUsecaseImpl).VerifyEmail")
	}

	err = u.UserCache.Delete(ctx, user.ID)
	logkit.LogIfErr(err)

	return nil
}
