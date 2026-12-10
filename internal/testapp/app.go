// Package testapp wires the smallest set of Cosmos SDK 0.55 keepers that the
// tokenfactory keeper and wasm binding tests need: auth, bank, staking,
// distribution, wasm and tokenfactory, with message and query routers.
//
// It is a test harness, not a chain: there is no BaseApp, ABCI, ante handler
// or CLI. The wiring mirrors wasmd's own keeper test input
// (x/wasm/keeper/test_common.go) plus the tokenfactory keeper and its wasm
// bindings, configured the way the removed simapp configured them.
package testapp

import (
	"testing"
	"time"

	wasmkeeper "github.com/CosmWasm/wasmd/x/wasm/keeper"
	"github.com/CosmWasm/wasmd/x/wasm/keeper/wasmtesting"
	wasmtypes "github.com/CosmWasm/wasmd/x/wasm/types"
	"github.com/strangelove-ventures/tokenfactory/x/tokenfactory"
	"github.com/strangelove-ventures/tokenfactory/x/tokenfactory/bindings"
	tokenfactorykeeper "github.com/strangelove-ventures/tokenfactory/x/tokenfactory/keeper"
	tokenfactorytypes "github.com/strangelove-ventures/tokenfactory/x/tokenfactory/types"
	"github.com/stretchr/testify/require"

	tmproto "github.com/cometbft/cometbft/proto/tendermint/types"

	dbm "github.com/cosmos/cosmos-db"
	ibcexported "github.com/cosmos/ibc-go/v11/modules/core/exported"
	ibckeeper "github.com/cosmos/ibc-go/v11/modules/core/keeper"

	"cosmossdk.io/log/v2"

	"github.com/cosmos/cosmos-sdk/baseapp"
	"github.com/cosmos/cosmos-sdk/codec"
	codectypes "github.com/cosmos/cosmos-sdk/codec/types"
	"github.com/cosmos/cosmos-sdk/runtime"
	"github.com/cosmos/cosmos-sdk/std"
	"github.com/cosmos/cosmos-sdk/store/v2"
	storetypes "github.com/cosmos/cosmos-sdk/store/v2/types"
	sdk "github.com/cosmos/cosmos-sdk/types"
	"github.com/cosmos/cosmos-sdk/types/module"
	moduletestutil "github.com/cosmos/cosmos-sdk/types/module/testutil"
	"github.com/cosmos/cosmos-sdk/x/auth"
	authcodec "github.com/cosmos/cosmos-sdk/x/auth/codec"
	authkeeper "github.com/cosmos/cosmos-sdk/x/auth/keeper"
	authtypes "github.com/cosmos/cosmos-sdk/x/auth/types"
	"github.com/cosmos/cosmos-sdk/x/bank"
	bankkeeper "github.com/cosmos/cosmos-sdk/x/bank/keeper"
	banktypes "github.com/cosmos/cosmos-sdk/x/bank/types"
	"github.com/cosmos/cosmos-sdk/x/distribution"
	distrkeeper "github.com/cosmos/cosmos-sdk/x/distribution/keeper"
	distrtypes "github.com/cosmos/cosmos-sdk/x/distribution/types"
	govtypes "github.com/cosmos/cosmos-sdk/x/gov/types"
	minttypes "github.com/cosmos/cosmos-sdk/x/mint/types"
	"github.com/cosmos/cosmos-sdk/x/staking"
	stakingkeeper "github.com/cosmos/cosmos-sdk/x/staking/keeper"
	stakingtypes "github.com/cosmos/cosmos-sdk/x/staking/types"
	upgradekeeper "github.com/cosmos/cosmos-sdk/x/upgrade/keeper"
	upgradetypes "github.com/cosmos/cosmos-sdk/x/upgrade/types"
)

// ChainID is the chain id of every test context.
const ChainID = "testing"

// BondDenom is the staking denom, and the denom of the default tokenfactory
// denom creation fee.
var BondDenom = sdk.DefaultBondDenom

// TokenFactoryCapabilities are the capabilities the removed simapp enabled.
var TokenFactoryCapabilities = []string{
	tokenfactorytypes.EnableBurnFrom,
	tokenfactorytypes.EnableForceTransfer,
	tokenfactorytypes.EnableSetMetadata,
	tokenfactorytypes.EnableSudoMint,
	tokenfactorytypes.EnableCommunityPoolFeeFunding,
}

// maccPerms are the module account permissions of the removed simapp, minus
// the modules this harness does not wire.
var maccPerms = map[string][]string{
	authtypes.FeeCollectorName:          nil,
	distrtypes.ModuleName:               nil,
	minttypes.ModuleName:                {authtypes.Minter},
	stakingtypes.BondedPoolName:         {authtypes.Burner, authtypes.Staking},
	stakingtypes.NotBondedPoolName:      {authtypes.Burner, authtypes.Staking},
	stakingtypes.KeyRotationFeePoolName: {authtypes.Burner},
	govtypes.ModuleName:                 {authtypes.Burner},
	wasmtypes.ModuleName:                {authtypes.Burner},
	tokenfactorytypes.ModuleName:        {authtypes.Minter, authtypes.Burner},
}

// TokenFactoryApp holds the wired keepers and routers.
type TokenFactoryApp struct {
	Codec             codec.Codec
	InterfaceRegistry codectypes.InterfaceRegistry
	MultiStore        storetypes.CommitMultiStore

	msgRouter   *baseapp.MsgServiceRouter
	queryRouter *baseapp.GRPCQueryRouter

	AccountKeeper      authkeeper.AccountKeeper
	BankKeeper         bankkeeper.BaseKeeper
	StakingKeeper      *stakingkeeper.Keeper
	DistrKeeper        distrkeeper.Keeper
	WasmKeeper         *wasmkeeper.Keeper
	TokenFactoryKeeper tokenfactorykeeper.Keeper
}

// MsgServiceRouter returns the router wasm dispatches contract messages to.
func (app *TokenFactoryApp) MsgServiceRouter() *baseapp.MsgServiceRouter { return app.msgRouter }

// GRPCQueryRouter returns the query router with every wired module's query service.
func (app *TokenFactoryApp) GRPCQueryRouter() *baseapp.GRPCQueryRouter { return app.queryRouter }

// Setup wires a fresh app on an in-memory store, runs the tokenfactory default
// genesis, and returns a deliver-tx context at height 1.
func Setup(t testing.TB) (sdk.Context, *TokenFactoryApp) {
	t.Helper()

	keys := storetypes.NewKVStoreKeys(
		authtypes.StoreKey, banktypes.StoreKey, stakingtypes.StoreKey,
		distrtypes.StoreKey, upgradetypes.StoreKey, ibcexported.StoreKey,
		wasmtypes.StoreKey, tokenfactorytypes.StoreKey,
	)
	db := dbm.NewMemDB()
	ms := store.NewCommitMultiStore(db, log.NewNopLogger())
	for _, k := range keys {
		ms.MountStoreWithDB(k, storetypes.StoreTypeIAVL, db)
	}
	require.NoError(t, ms.LoadLatestVersion())

	ctx := sdk.NewContext(ms, tmproto.Header{
		Height:  1,
		ChainID: ChainID,
		Time:    time.Date(2026, time.January, 1, 0, 0, 0, 0, time.UTC),
	}, false, log.NewNopLogger())

	encodingConfig := moduletestutil.MakeTestEncodingConfig(
		auth.AppModule{},
		bank.AppModule{},
		staking.AppModule{},
		distribution.AppModule{},
		tokenfactory.AppModule{},
	)
	std.RegisterInterfaces(encodingConfig.InterfaceRegistry)
	wasmtypes.RegisterInterfaces(encodingConfig.InterfaceRegistry)
	cdc := encodingConfig.Codec

	govAuthority := authtypes.NewModuleAddress(govtypes.ModuleName).String()

	accountKeeper := authkeeper.NewAccountKeeper(
		cdc,
		runtime.NewKVStoreService(keys[authtypes.StoreKey]),
		authtypes.ProtoBaseAccount,
		maccPerms,
		authcodec.NewBech32Codec(sdk.GetConfig().GetBech32AccountAddrPrefix()),
		sdk.GetConfig().GetBech32AccountAddrPrefix(),
		govAuthority,
	)
	require.NoError(t, accountKeeper.Params.Set(ctx, authtypes.DefaultParams()))

	blockedAddrs := make(map[string]bool)
	for acc := range maccPerms {
		blockedAddrs[authtypes.NewModuleAddress(acc).String()] = true
	}
	bankKeeper := bankkeeper.NewBaseKeeper(
		cdc,
		runtime.NewKVStoreService(keys[banktypes.StoreKey]),
		accountKeeper,
		blockedAddrs,
		govAuthority,
		log.NewNopLogger(),
	)
	require.NoError(t, bankKeeper.SetParams(ctx, banktypes.DefaultParams()))

	stakingKeeper := stakingkeeper.NewKeeper(
		cdc,
		runtime.NewKVStoreService(keys[stakingtypes.StoreKey]),
		accountKeeper,
		bankKeeper,
		govAuthority,
		authcodec.NewBech32Codec(sdk.GetConfig().GetBech32ValidatorAddrPrefix()),
		authcodec.NewBech32Codec(sdk.GetConfig().GetBech32ConsensusAddrPrefix()),
	)
	stakingParams := stakingtypes.DefaultParams()
	stakingParams.BondDenom = BondDenom
	require.NoError(t, stakingKeeper.SetParams(ctx, stakingParams))

	distrKeeper := distrkeeper.NewKeeper(
		cdc,
		runtime.NewKVStoreService(keys[distrtypes.StoreKey]),
		accountKeeper,
		bankKeeper,
		stakingKeeper,
		authtypes.FeeCollectorName,
		govAuthority,
	)
	require.NoError(t, distrKeeper.Params.Set(ctx, distrtypes.DefaultParams()))
	require.NoError(t, distrKeeper.FeePool.Set(ctx, distrtypes.InitialFeePool()))
	stakingKeeper.SetHooks(distrKeeper.Hooks())

	upgradeKeeper := upgradekeeper.NewKeeper(
		map[int64]bool{},
		runtime.NewKVStoreService(keys[upgradetypes.StoreKey]),
		cdc,
		t.TempDir(),
		nil,
		govAuthority,
	)
	ibcKeeper := ibckeeper.NewKeeper(
		cdc,
		runtime.NewKVStoreService(keys[ibcexported.StoreKey]),
		upgradeKeeper,
		govAuthority,
	)

	queryRouter := baseapp.NewGRPCQueryRouter()
	queryRouter.SetInterfaceRegistry(encodingConfig.InterfaceRegistry)
	msgRouter := baseapp.NewMsgServiceRouter()
	msgRouter.SetInterfaceRegistry(encodingConfig.InterfaceRegistry)

	app := &TokenFactoryApp{
		Codec:             cdc,
		InterfaceRegistry: encodingConfig.InterfaceRegistry,
		MultiStore:        ms,
		msgRouter:         msgRouter,
		queryRouter:       queryRouter,
		AccountKeeper:     accountKeeper,
		BankKeeper:        bankKeeper,
		StakingKeeper:     stakingKeeper,
		DistrKeeper:       distrKeeper,
	}

	app.TokenFactoryKeeper = tokenfactorykeeper.NewKeeper(
		cdc,
		keys[tokenfactorytypes.StoreKey],
		maccPerms,
		accountKeeper,
		bankKeeper,
		distrKeeper,
		TokenFactoryCapabilities,
		tokenfactorykeeper.DefaultIsSudoAdminFunc,
		govAuthority,
	)

	wasmKeeper := wasmkeeper.NewKeeper(
		cdc,
		runtime.NewKVStoreService(keys[wasmtypes.StoreKey]),
		accountKeeper,
		bankKeeper,
		stakingKeeper,
		distrkeeper.NewQuerier(distrKeeper),
		ibcKeeper.ChannelKeeper,
		ibcKeeper.ChannelKeeper,
		ibcKeeper.ChannelKeeperV2,
		wasmtesting.MockIBCTransferKeeper{},
		msgRouter,
		queryRouter,
		t.TempDir(),
		wasmtypes.DefaultNodeConfig(),
		wasmtypes.VMConfig{},
		append(wasmkeeper.BuiltInCapabilities(), "token_factory"),
		govAuthority,
		bindings.RegisterCustomPlugins(bankKeeper, &app.TokenFactoryKeeper)...,
	)
	require.NoError(t, wasmKeeper.SetParams(ctx, wasmtypes.DefaultParams()))
	app.WasmKeeper = &wasmKeeper

	mm := module.NewManager(
		bank.NewAppModule(cdc, bankKeeper, accountKeeper),
		staking.NewAppModule(cdc, stakingKeeper, accountKeeper, bankKeeper),
		distribution.NewAppModule(cdc, distrKeeper, accountKeeper, bankKeeper, stakingKeeper),
		tokenfactory.NewAppModule(app.TokenFactoryKeeper, accountKeeper, bankKeeper),
	)
	require.NoError(t, mm.RegisterServices(module.NewConfigurator(cdc, msgRouter, queryRouter)))
	wasmtypes.RegisterMsgServer(msgRouter, wasmkeeper.NewMsgServerImpl(app.WasmKeeper))
	wasmtypes.RegisterQueryServer(queryRouter, wasmkeeper.Querier(app.WasmKeeper))

	app.TokenFactoryKeeper.InitGenesis(ctx, *tokenfactorytypes.DefaultGenesis())

	return ctx, app
}
