package auction

import (
	"context"
	"fullcycle-auction_go/configuration/logger"
	"fullcycle-auction_go/internal/entity/auction_entity"
	"fullcycle-auction_go/internal/internal_error"
	"os"
	"sync"
	"time"

	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/mongo"
)

func getAuctionDuration() time.Duration {
	auctionInterval := os.Getenv("AUCTION_DURATION")
	duration, err := time.ParseDuration(auctionInterval)
	if err != nil {
		return time.Minute * 5
	}

	return duration
}

type AuctionEntityMongo struct {
	Id              string                          `bson:"_id"`
	ProductName     string                          `bson:"product_name"`
	Category        string                          `bson:"category"`
	Description     string                          `bson:"description"`
	Condition       auction_entity.ProductCondition `bson:"condition"`
	Status          auction_entity.AuctionStatus    `bson:"status"`
	Timestamp       int64                           `bson:"timestamp"`
	AuctionDuration int64                           `bson:"auction_duration"`
	CloseAt         int64                           `bson:"close_at"`
}
type AuctionRepository struct {
	Collection            *mongo.Collection
	auctionStatusMap      map[string]auction_entity.AuctionStatus
	auctionEndTimeMap     map[string]time.Time
	auctionStatusMapMutex *sync.Mutex
	auctionEndTimeMutex   *sync.Mutex
}

func NewAuctionRepository(database *mongo.Database) *AuctionRepository {
	return &AuctionRepository{
		Collection:            database.Collection("auctions"),
		auctionStatusMap:      make(map[string]auction_entity.AuctionStatus),
		auctionEndTimeMap:     make(map[string]time.Time),
		auctionStatusMapMutex: &sync.Mutex{},
		auctionEndTimeMutex:   &sync.Mutex{},
	}
}

// CachedStatus retorna o status do leilão guardado em memória, se existir.
func (ar *AuctionRepository) CachedStatus(id string) (auction_entity.AuctionStatus, bool) {
	ar.auctionStatusMapMutex.Lock()
	defer ar.auctionStatusMapMutex.Unlock()

	status, ok := ar.auctionStatusMap[id]
	return status, ok
}

// CachedEndTime retorna o horário de fechamento do leilão guardado em memória, se existir.
func (ar *AuctionRepository) CachedEndTime(id string) (time.Time, bool) {
	ar.auctionEndTimeMutex.Lock()
	defer ar.auctionEndTimeMutex.Unlock()

	endTime, ok := ar.auctionEndTimeMap[id]
	return endTime, ok
}

// CacheAuction guarda status e horário de fechamento do leilão em memória.
func (ar *AuctionRepository) CacheAuction(id string, status auction_entity.AuctionStatus, closeAt time.Time) {
	ar.auctionStatusMapMutex.Lock()
	ar.auctionStatusMap[id] = status
	ar.auctionStatusMapMutex.Unlock()

	ar.auctionEndTimeMutex.Lock()
	ar.auctionEndTimeMap[id] = closeAt
	ar.auctionEndTimeMutex.Unlock()
}

// setCachedStatus atualiza apenas o status do leilão em memória.
func (ar *AuctionRepository) setCachedStatus(id string, status auction_entity.AuctionStatus) {
	ar.auctionStatusMapMutex.Lock()
	defer ar.auctionStatusMapMutex.Unlock()

	ar.auctionStatusMap[id] = status
}

func (ar *AuctionRepository) CreateAuction(
	ctx context.Context,
	auctionEntity *auction_entity.Auction) *internal_error.InternalError {
	AD := getAuctionDuration()

	auctionEntityMongo := &AuctionEntityMongo{
		Id:              auctionEntity.Id,
		ProductName:     auctionEntity.ProductName,
		Category:        auctionEntity.Category,
		Description:     auctionEntity.Description,
		Condition:       auctionEntity.Condition,
		Status:          auctionEntity.Status,
		Timestamp:       auctionEntity.Timestamp.Unix(),
		AuctionDuration: int64(AD.Seconds()),
		CloseAt:         auctionEntity.Timestamp.Add(AD).Unix(),
	}
	_, err := ar.Collection.InsertOne(ctx, auctionEntityMongo)
	if err != nil {
		logger.Error("Error trying to insert auction", err)
		return internal_error.NewInternalServerError("Error trying to insert auction")
	}

	go ar.createAuctionDurationTimer(auctionEntityMongo)

	return nil
}

func (ar *AuctionRepository) closeAuction(
	ctx context.Context,
	auctionEntityMongo *AuctionEntityMongo) *internal_error.InternalError {

	_, err := ar.Collection.UpdateOne(ctx, bson.D{{Key: "_id", Value: auctionEntityMongo.Id}}, bson.D{{Key: "$set", Value: auctionEntityMongo}})
	if err != nil {
		logger.Error("Error trying to insert auction", err)
		return internal_error.NewInternalServerError("Error trying to insert auction")
	}

	return nil
}

func (ar *AuctionRepository) createAuctionDurationTimer(ae *AuctionEntityMongo) {
	timer := time.NewTimer(time.Duration(ae.AuctionDuration) * time.Second)
	<-timer.C

	ae.Status = auction_entity.Completed

	ar.setCachedStatus(ae.Id, ae.Status)

	ar.closeAuction(context.Background(), ae)

}
