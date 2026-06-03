// Copyright (c) 2025 The Jaeger Authors.
// SPDX-License-Identifier: Apache-2.0

package integration

import (
	"context"
	"testing"

	"github.com/open-telemetry/opentelemetry-collector-contrib/extension/basicauthextension"
	"github.com/stretchr/testify/require"
	"go.opentelemetry.io/collector/config/configoptional"
	"go.opentelemetry.io/collector/featuregate"

	"github.com/jaegertracing/jaeger/internal/storage/integration/capabilities"
	ch "github.com/jaegertracing/jaeger/internal/storage/v2/clickhouse"
	"github.com/jaegertracing/jaeger/internal/telemetry"
	"github.com/jaegertracing/jaeger/internal/testutils"
)

type ClickHouseStorageIntegration struct {
	StorageIntegration
	factory *ch.Factory
}

func (s *ClickHouseStorageIntegration) initialize(t *testing.T) {
	require.NoError(t, featuregate.GlobalRegistry().Set("storage.clickhouse", true))
	t.Cleanup(func() {
		require.NoError(t, featuregate.GlobalRegistry().Set("storage.clickhouse", false))
	})

	cfg := ch.Configuration{
		Addresses:    []string{"127.0.0.1:9000"},
		Database:     "jaeger",
		CreateSchema: true,
		Auth: ch.Authentication{
			Basic: configoptional.Some(basicauthextension.ClientAuthSettings{
				Username: "default",
				Password: "password",
			}),
		},
	}
	f, err := ch.NewFactory(context.Background(), cfg, telemetry.NoopSettings())
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, f.Close()) })
	s.factory = f

	s.TraceReader, err = f.CreateTraceReader()
	require.NoError(t, err)
	s.TraceWriter, err = f.CreateTraceWriter()
	require.NoError(t, err)
	s.DependencyReader, err = f.CreateDependencyReader()
	require.NoError(t, err)
	s.DependencyWriter, err = f.CreateDependencyWriter()
	require.NoError(t, err)
}

func (s *ClickHouseStorageIntegration) cleanUp(t *testing.T) {
	require.NoError(t, s.factory.Purge(context.Background()))
}

func TestClickHouseStorage(t *testing.T) {
	SkipUnlessEnv(t, "clickhouse")
	t.Cleanup(func() {
		testutils.VerifyGoLeaksOnce(t)
	})
	s := &ClickHouseStorageIntegration{
		StorageIntegration: StorageIntegration{
			Capabilities: capabilities.ClickHouse(),
		},
	}
	s.CleanUp = s.cleanUp
	s.initialize(t)
	s.RunAll(t)
}

// TestClickHouseSpanWithLinkAttributes writes a span containing link attributes
// and verifies the INSERT succeeds. This exercises the MV push path for
// link_attribute_metadata_mv, which references links.bool_attributes.key as a
// subcolumn. That subcolumn only exists when the spans table is created with
// SETTINGS flatten_nested=0; without it the INSERT fails with
// "Not found column or subcolumn links.bool_attributes.key in block".
func TestClickHouseSpanWithLinkAttributes(t *testing.T) {
	SkipUnlessEnv(t, "clickhouse")
	s := &ClickHouseStorageIntegration{
		StorageIntegration: StorageIntegration{
			Capabilities: capabilities.ClickHouse(),
		},
	}
	s.CleanUp = s.cleanUp
	s.initialize(t)
	defer s.cleanUp(t)

	trace := s.getTraceFixture(t, "link_attributes_trace")
	err := s.TraceWriter.WriteTraces(context.Background(), trace)
	require.NoError(t, err, "writing span with link attributes should succeed; "+
		"failure indicates spans table was created without SETTINGS flatten_nested=0")
}
