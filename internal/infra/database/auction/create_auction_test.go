package auction

import (
	"context"
	"testing"
	"time"

	"fullcycle-auction_go/internal/entity/auction_entity"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/testcontainers/testcontainers-go"
	"github.com/testcontainers/testcontainers-go/modules/mongodb"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"
)

// setupMongoContainer sobe um MongoDB efêmero via testcontainers e devolve a
// database conectada, cuidando da limpeza ao fim do teste.
func setupMongoContainer(ctx context.Context, t *testing.T) *mongo.Database {
	t.Helper()

	mongoContainer, err := mongodb.Run(ctx, "mongo:latest")
	require.NoError(t, err, "erro ao subir o container do mongo")
	t.Cleanup(func() {
		_ = testcontainers.TerminateContainer(mongoContainer)
	})

	uri, err := mongoContainer.ConnectionString(ctx)
	require.NoError(t, err, "erro ao obter a connection string")

	client, err := mongo.Connect(ctx, options.Client().ApplyURI(uri))
	require.NoError(t, err, "erro ao conectar no mongo")
	t.Cleanup(func() {
		_ = client.Disconnect(ctx)
	})

	require.NoError(t, client.Ping(ctx, nil), "erro ao pingar o mongo")

	return client.Database("auctions_test")
}

// TestCreateAuction_ClosesAutomatically comprova que, após o tempo definido em
// AUCTION_DURATION, o leilão é fechado automaticamente (status Completed) sem
// nenhuma intervenção manual.
func TestCreateAuction_ClosesAutomatically(t *testing.T) {
	if testing.Short() {
		t.Skip("pulando teste de integração no modo -short")
	}

	// A duração precisa ser curta para o teste, mas maior que zero para que o
	// leilão seja criado ainda aberto.
	const auctionDuration = 3 * time.Second
	t.Setenv("AUCTION_DURATION", auctionDuration.String())

	ctx := context.Background()
	database := setupMongoContainer(ctx, t)
	repository := NewAuctionRepository(database)

	auction, err := auction_entity.CreateAuction(
		"Playstation 5",
		"Games",
		"Console Playstation 5 edição especial",
		auction_entity.New,
	)
	require.Nil(t, err, "erro ao montar a entidade de leilão")

	// Passo 1: criar o leilão -> deve nascer aberto (Active).
	require.Nil(t, repository.CreateAuction(ctx, auction))

	created, err := repository.FindAuctionById(ctx, auction.Id)
	require.Nil(t, err)
	assert.Equal(t, auction_entity.Active, created.Status,
		"o leilão deveria ser criado com status aberto (Active)")

	// Passo 2: aguardar o tempo configurado em AUCTION_DURATION (+ folga).
	time.Sleep(auctionDuration + 2*time.Second)

	// Passo 3: verificar que o status mudou sozinho para Completed.
	closed, err := repository.FindAuctionById(ctx, auction.Id)
	require.Nil(t, err)
	assert.Equal(t, auction_entity.Completed, closed.Status,
		"o leilão deveria ter sido fechado automaticamente (Completed)")
}
