package bgp

import (
	"context"
	"errors"
	"fmt"
	"net/netip"
	"os"
	"slices"
	"sort"
	"syscall"
	"time"

	"github.com/golang/protobuf/ptypes/any"
	api "github.com/osrg/gobgp/v3/api"
	gobgpconfig "github.com/osrg/gobgp/v3/pkg/config"
	"github.com/osrg/gobgp/v3/pkg/config/oc"
	"github.com/osrg/gobgp/v3/pkg/server"
	log "github.com/sirupsen/logrus"
	"google.golang.org/protobuf/types/known/anypb"

	"github.com/netspeedy/blackhole-threats/internal/config"
	"github.com/netspeedy/blackhole-threats/internal/feed"
	"github.com/netspeedy/blackhole-threats/internal/logging"
)

type Server struct {
	server   *server.BgpServer
	asn      uint32
	routerID string
	feeds    feedReader
	// statusInterval is how often Run logs Status, an hour unless a test sets it.
	statusInterval time.Duration
}

// errNoFeedRead is why a refresh in which every feed failed has failed. Each community still keeps
// its previous routes.
var errNoFeedRead = errors.New("no feed could be read")

type routeState struct {
	prefix      netip.Prefix
	communities []config.Community
}

type feedReader interface {
	ReadMany(ctx context.Context, feeds ...config.Feed) feed.ReadResult
}

// New starts the embedded GoBGP server with configSet, logging through output. Feeds are read
// with limits applied, so nothing shorter than them is announced.
func New(configSet *oc.BgpConfigSet, limits config.Limits, output *logging.Output) (*Server, error) {
	bgpServer := server.NewBgpServer(
		server.LoggerOption(logging.NewGoBGPLogger(log.StandardLogger().GetLevel(), output)),
	)
	go bgpServer.Serve()

	if _, err := gobgpconfig.InitialConfig(context.Background(), bgpServer, configSet, true); err != nil {
		return nil, err
	}

	return &Server{
		server:   bgpServer,
		asn:      configSet.Global.Config.As,
		routerID: configSet.Global.Config.RouterId,
		feeds:    feed.Reader{Limits: limits},
	}, nil
}

func (s *Server) Run(ctx context.Context, feeds []config.Feed, refreshInterval time.Duration, refreshSignals <-chan os.Signal, runOnce bool) error {
	// main has already checked this, but a feed that ends up with no community must never reach
	// buildRouteTable, so check again rather than rely on it.
	if err := config.ValidateFeeds(feeds, s.asn); err != nil {
		logging.With("config").WithError(err).Error("Feed config invalid")
		return err
	}

	timer := time.NewTimer(0)
	defer timer.Stop()

	var status <-chan time.Time
	if !runOnce {
		interval := s.statusInterval
		if interval <= 0 {
			interval = time.Hour
		}
		ticker := time.NewTicker(interval)
		defer ticker.Stop()
		status = ticker.C
	}

	current := map[string]routeState{}
	var lastRefresh, nextRefresh time.Time
	for {
		select {
		case <-timer.C:
			next, err := s.refresh(ctx, feeds, current)
			if err != nil {
				return err
			}

			current = next
			lastRefresh = time.Now()
			if runOnce {
				return nil
			}
			timer.Reset(refreshInterval)
			nextRefresh = lastRefresh.Add(refreshInterval)
		case sig := <-refreshSignals:
			logging.With("refresh", "signal", SignalName(sig)).Info("Refresh requested")
			if !timer.Stop() {
				select {
				case <-timer.C:
				default:
				}
			}
			timer.Reset(0)
		case <-status:
			s.logStatus(len(current), lastRefresh, nextRefresh)
		case <-ctx.Done():
			return nil
		}
	}
}

// refresh reads the feeds, brings GoBGP's routes into line with them and returns the new route
// table. It logs one Refresh finished line whatever happens.
func (s *Server) refresh(ctx context.Context, feeds []config.Feed, current map[string]routeState) (map[string]routeState, error) {
	started := time.Now()
	next, failedFeeds := s.buildRouteTable(ctx, feeds, current)

	withdrawn, err := s.withdrawStale(current, next)
	announced := 0
	if err == nil {
		announced, err = s.announceFresh(current, next)
	}

	result := "success"
	switch {
	case err != nil:
		result = "failed"
		logging.With("refresh").WithError(err).Error("Route update failed")
	case ctx.Err() != nil:
		result = "stopped"
	case len(feeds) > 0 && failedFeeds == len(feeds):
		result = "failed"
		logging.With("refresh", "feeds", len(feeds)).WithError(errNoFeedRead).Error("All feeds failed")
	}

	summary := []interface{}{"result", result, "feeds", len(feeds)}
	if failedFeeds > 0 {
		summary = append(summary, "failed_feeds", failedFeeds)
	}
	if err == nil {
		summary = append(summary, "prefixes", len(next))
	}
	summary = append(summary, "added", announced, "removed", withdrawn, "duration", time.Since(started))
	logging.With("refresh", summary...).Info("Refresh finished")

	return next, err
}

func (s *Server) logStatus(prefixes int, lastRefresh, nextRefresh time.Time) {
	up, configured, err := s.peerCounts()
	if err != nil {
		logging.With("server").WithError(err).Warn("Peer list failed")
	}
	logging.With("server",
		"state", "serving",
		"peers", fmt.Sprintf("%d/%d", up, configured),
		"prefixes", prefixes,
		"last_refresh", timeOrNever(lastRefresh),
		"next_refresh", timeOrNever(nextRefresh),
	).Info("Status")
}

// peerCounts returns how many of GoBGP's neighbors have an established session, and how many
// there are.
func (s *Server) peerCounts() (up, configured int, err error) {
	err = s.server.ListPeer(context.Background(), &api.ListPeerRequest{}, func(peer *api.Peer) {
		configured++
		if peer.GetState().GetSessionState() == api.PeerState_ESTABLISHED {
			up++
		}
	})
	return up, configured, err
}

func timeOrNever(t time.Time) interface{} {
	if t.IsZero() {
		return "never"
	}
	return t
}

// SignalName is the usual name of a signal blackhole-threats handles, such as SIGHUP.
func SignalName(sig os.Signal) string {
	switch sig {
	case syscall.SIGUSR1:
		return "SIGUSR1"
	case syscall.SIGHUP:
		return "SIGHUP"
	case syscall.SIGTERM:
		return "SIGTERM"
	case os.Interrupt:
		return "SIGINT"
	default:
		return sig.String()
	}
}

// buildRouteTable returns the routes the feeds give, with a community whose feeds didn't all read
// keeping its previous routes, and how many feeds failed.
func (s *Server) buildRouteTable(ctx context.Context, feeds []config.Feed, previous map[string]routeState) (map[string]routeState, int) {
	defaultCommunity, _ := config.DefaultCommunity(s.asn)
	grouped := map[config.Community][]config.Feed{}
	for _, source := range feeds {
		community := source.Community
		if community == 0 {
			// Run has refused feeds without a community when the local ASN has no default.
			community = defaultCommunity
		}
		grouped[community] = append(grouped[community], source)
	}

	communities := make([]config.Community, 0, len(grouped))
	for community := range grouped {
		communities = append(communities, community)
	}
	sort.Slice(communities, func(i, j int) bool { return communities[i] < communities[j] })

	routes := map[string]routeState{}
	failedFeeds := 0
	for _, community := range communities {
		sources := grouped[community]
		result := s.feeds.ReadMany(ctx, sources...)

		if len(result.FailedSources) > 0 {
			failedFeeds += len(result.FailedSources)
			carried := carryForwardCommunityRoutes(routes, previous, community)
			logging.With("refresh",
				"community", community.String(),
				"feeds", len(sources),
				"failed", len(result.FailedSources),
				"prefixes", carried,
			).Warn("Previous routes kept")
			continue
		}

		logging.With("refresh",
			"community", community.String(),
			"feeds", len(sources),
			"read", result.Count,
			"dropped", result.Dropped,
			"prefixes", len(result.Prefixes),
		).Info("Community prepared")

		for _, prefix := range result.Prefixes {
			key := prefix.String()
			state := routes[key]
			state.prefix = prefix
			state.communities = append(state.communities, community)
			routes[key] = state
		}
	}

	for key, state := range routes {
		state.communities = uniqueCommunities(state.communities)
		routes[key] = state
	}

	return routes, failedFeeds
}

func carryForwardCommunityRoutes(next, previous map[string]routeState, community config.Community) int {
	count := 0
	for key, state := range previous {
		if !slices.Contains(state.communities, community) {
			continue
		}

		current := next[key]
		current.prefix = state.prefix
		current.communities = append(current.communities, community)
		next[key] = current
		count++
	}

	return count
}

func (s *Server) withdrawStale(previous, next map[string]routeState) (int, error) {
	count := 0
	for key, route := range previous {
		if replacement, ok := next[key]; ok && slices.Equal(route.communities, replacement.communities) {
			continue
		}

		if err := s.publishRoute(route.prefix, nil); err != nil {
			return count, err
		}
		count++
	}

	return count, nil
}

func (s *Server) announceFresh(previous, next map[string]routeState) (int, error) {
	count := 0
	for key, route := range next {
		if existing, ok := previous[key]; ok && slices.Equal(route.communities, existing.communities) {
			continue
		}

		if err := s.publishRoute(route.prefix, route.communities); err != nil {
			return count, err
		}
		count++
	}

	return count, nil
}

func (s *Server) publishRoute(prefix netip.Prefix, communities []config.Community) error {
	nlri, err := anypb.New(&api.IPAddressPrefix{
		Prefix:    prefix.Addr().String(),
		PrefixLen: uint32(prefix.Bits()),
	})
	if err != nil {
		return err
	}

	originAttr, err := anypb.New(&api.OriginAttribute{Origin: 0})
	if err != nil {
		return err
	}

	attrs := []*any.Any{originAttr}
	var family *api.Family

	if prefix.Addr().Is4() {
		family = &api.Family{Afi: api.Family_AFI_IP, Safi: api.Family_SAFI_UNICAST}
		nextHopAttr, err := anypb.New(&api.NextHopAttribute{NextHop: s.routerID})
		if err != nil {
			return err
		}
		attrs = append(attrs, nextHopAttr)
	} else {
		family = &api.Family{Afi: api.Family_AFI_IP6, Safi: api.Family_SAFI_UNICAST}
		nextHopAttr, err := anypb.New(&api.MpReachNLRIAttribute{
			Family:   family,
			Nlris:    []*any.Any{nlri},
			NextHops: []string{"::ffff:" + s.routerID},
		})
		if err != nil {
			return err
		}
		attrs = append(attrs, nextHopAttr)
	}

	if len(communities) > 0 {
		communitiesAttr, err := anypb.New(&api.CommunitiesAttribute{
			Communities: communitiesToUint32(communities),
		})
		if err != nil {
			return err
		}
		attrs = append(attrs, communitiesAttr)
	}

	_, err = s.server.AddPath(context.Background(), &api.AddPathRequest{
		Path: &api.Path{
			Family:     family,
			Nlri:       nlri,
			Pattrs:     attrs,
			IsWithdraw: len(communities) == 0,
		},
	})

	return err
}

func communitiesToUint32(communities []config.Community) []uint32 {
	values := make([]uint32, len(communities))
	for i, community := range communities {
		values[i] = community.Uint32()
	}
	return values
}

func uniqueCommunities(communities []config.Community) []config.Community {
	if len(communities) < 2 {
		return communities
	}

	sort.Slice(communities, func(i, j int) bool { return communities[i] < communities[j] })
	result := communities[:1]
	for _, community := range communities[1:] {
		if community != result[len(result)-1] {
			result = append(result, community)
		}
	}
	return result
}

func (s *Server) Stop() error {
	return s.server.StopBgp(context.Background(), &api.StopBgpRequest{})
}
