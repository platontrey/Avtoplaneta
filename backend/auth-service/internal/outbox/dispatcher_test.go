package outbox

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"

	"auth-service/db/sqlc"
	"auth-service/internal/domain"
)

type MockUserRepo struct {
	mock.Mock
}

func (m *MockUserRepo) Create(ctx context.Context, user *domain.User) (*domain.User, error) {
	args := m.Called(ctx, user)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*domain.User), args.Error(1)
}
func (m *MockUserRepo) FindByID(ctx context.Context, id int64) (*domain.User, error) {
	args := m.Called(ctx, id)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*domain.User), args.Error(1)
}
func (m *MockUserRepo) FindByEmailOrName(ctx context.Context, identifier string) (*domain.User, error) {
	args := m.Called(ctx, identifier)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*domain.User), args.Error(1)
}
func (m *MockUserRepo) Update(ctx context.Context, id int64, params domain.UpdateUserParams) (*domain.User, error) {
	args := m.Called(ctx, id, params)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*domain.User), args.Error(1)
}
func (m *MockUserRepo) Delete(ctx context.Context, id int64) error {
	return m.Called(ctx, id).Error(0)
}
func (m *MockUserRepo) FindAll(ctx context.Context) ([]domain.User, error) {
	args := m.Called(ctx)
	return args.Get(0).([]domain.User), args.Error(1)
}
func (m *MockUserRepo) ExistsByEmailOrName(ctx context.Context, email, name string) (bool, error) {
	args := m.Called(ctx, email, name)
	return args.Bool(0), args.Error(1)
}
func (m *MockUserRepo) ExistsByUsername(ctx context.Context, username string) (bool, error) {
	args := m.Called(ctx, username)
	return args.Bool(0), args.Error(1)
}
func (m *MockUserRepo) CountAll(ctx context.Context) (int, error) {
	args := m.Called(ctx)
	return args.Int(0), args.Error(1)
}
func (m *MockUserRepo) CountByRole(ctx context.Context, role string) (int, error) {
	args := m.Called(ctx, role)
	return args.Int(0), args.Error(1)
}
func (m *MockUserRepo) FindByEmail(ctx context.Context, email string) (*domain.User, error) {
	args := m.Called(ctx, email)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*domain.User), args.Error(1)
}
func (m *MockUserRepo) UpdateProfile(ctx context.Context, id int64, name, username, inn string) (*domain.User, error) {
	args := m.Called(ctx, id, name, username, inn)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*domain.User), args.Error(1)
}
func (m *MockUserRepo) UpdatePassword(ctx context.Context, id int64, passwordHash string) error {
	return m.Called(ctx, id, passwordHash).Error(0)
}
func (m *MockUserRepo) IncrementTokenVersion(ctx context.Context, id int64) error {
	return m.Called(ctx, id).Error(0)
}
func (m *MockUserRepo) UpdateAvatar(ctx context.Context, id int64, avatarURL string) (*domain.User, error) {
	args := m.Called(ctx, id, avatarURL)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*domain.User), args.Error(1)
}
func (m *MockUserRepo) CreateOutboxEvent(ctx context.Context, aggregateType string, aggregateID int64, eventType string, payload []byte) error {
	return m.Called(ctx, aggregateType, aggregateID, eventType, payload).Error(0)
}
func (m *MockUserRepo) FetchPendingOutboxEvents(ctx context.Context, limit int32) ([]sqlc.OutboxEvent, error) {
	args := m.Called(ctx, limit)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).([]sqlc.OutboxEvent), args.Error(1)
}
func (m *MockUserRepo) MarkOutboxEventProcessed(ctx context.Context, id int64) error {
	return m.Called(ctx, id).Error(0)
}
func (m *MockUserRepo) MarkOutboxEventFailed(ctx context.Context, id int64, lastErr string) error {
	return m.Called(ctx, id, lastErr).Error(0)
}
func (m *MockUserRepo) CleanupProcessedOutboxEvents(ctx context.Context) error {
	return m.Called(ctx).Error(0)
}

type mockStreamPublisher struct {
	mock.Mock
}

func (m *mockStreamPublisher) Publish(ctx context.Context, stream string, values map[string]interface{}) error {
	return m.Called(ctx, stream, values).Error(0)
}

func TestDispatcher_ProcessSellerRenamed_Success(t *testing.T) {
	mockRepo := new(MockUserRepo)
	mockPub := new(mockStreamPublisher)

	dispatcher := NewDispatcherWithPublisher(nil, mockRepo, mockPub)

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Millisecond)
	defer cancel()

	payload, _ := json.Marshal(map[string]interface{}{"seller_id": 42, "name": "ИП Автомир"})
	event := sqlc.OutboxEvent{
		ID:            1,
		AggregateType: "user",
		AggregateID:   42,
		EventType:     "seller_renamed",
		Payload:       payload,
		Status:        "pending",
	}

	mockRepo.On("FetchPendingOutboxEvents", mock.Anything, int32(50)).Return([]sqlc.OutboxEvent{event}, nil).Once()
	mockPub.On("Publish", mock.Anything, "events:orders", mock.MatchedBy(func(v map[string]interface{}) bool {
		return v["type"] == "seller_renamed" && v["seller_id"] == "42" && v["name"] == "ИП Автомир"
	})).Return(nil).Once()
	mockRepo.On("MarkOutboxEventProcessed", mock.Anything, int64(1)).Return(nil)
	mockRepo.On("FetchPendingOutboxEvents", mock.Anything, int32(50)).Return([]sqlc.OutboxEvent{}, nil)

	err := dispatcher.Start(ctx)
	assert.NoError(t, err)

	mockRepo.AssertExpectations(t)
	mockPub.AssertExpectations(t)
}

func TestDispatcher_ProcessSellerRenamed_NilRedisClientTriggersRetry(t *testing.T) {
	mockRepo := new(MockUserRepo)
	dispatcher := NewDispatcher(nil, mockRepo, nil)

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Millisecond)
	defer cancel()

	payload, _ := json.Marshal(map[string]interface{}{"seller_id": 42, "name": "ИП Автомир"})
	event := sqlc.OutboxEvent{
		ID:            1,
		AggregateType: "user",
		AggregateID:   42,
		EventType:     "seller_renamed",
		Payload:       payload,
		Status:        "pending",
	}

	mockRepo.On("FetchPendingOutboxEvents", mock.Anything, int32(50)).Return([]sqlc.OutboxEvent{event}, nil).Once()
	mockRepo.On("MarkOutboxEventFailed", mock.Anything, int64(1), mock.MatchedBy(func(errStr string) bool {
		return assert.Contains(t, errStr, "redisClient is nil")
	})).Return(nil).Once()
	mockRepo.On("FetchPendingOutboxEvents", mock.Anything, int32(50)).Return([]sqlc.OutboxEvent{}, nil)

	err := dispatcher.Start(ctx)
	assert.NoError(t, err)

	mockRepo.AssertExpectations(t)
}

func TestDispatcher_ProcessSellerRenamed_TransientDBErrorTriggersRetry(t *testing.T) {
	mockRepo := new(MockUserRepo)
	dispatcher := NewDispatcher(nil, mockRepo, nil)

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Millisecond)
	defer cancel()

	event := sqlc.OutboxEvent{
		ID:            2,
		AggregateType: "seller",
		AggregateID:   43,
		EventType:     "seller_renamed",
		Payload:       []byte(`{}`),
		Status:        "pending",
	}

	mockRepo.On("FetchPendingOutboxEvents", mock.Anything, int32(50)).Return([]sqlc.OutboxEvent{event}, nil).Once()
	mockRepo.On("FindByID", mock.Anything, int64(43)).Return((*domain.User)(nil), errors.New("db timeout"))
	mockRepo.On("MarkOutboxEventFailed", mock.Anything, int64(2), mock.MatchedBy(func(errStr string) bool {
		return assert.Contains(t, errStr, "failed to fetch user 43")
	})).Return(nil)
	mockRepo.On("FetchPendingOutboxEvents", mock.Anything, int32(50)).Return([]sqlc.OutboxEvent{}, nil)

	err := dispatcher.Start(ctx)
	assert.NoError(t, err)
	mockRepo.AssertExpectations(t)
}
