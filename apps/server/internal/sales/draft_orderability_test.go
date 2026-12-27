package sales

import (
	"testing"

	"github.com/Mirai3103/open-pos/apps/server/internal/orderability"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestDraftLineUnavailableReason(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		reason  orderability.Reason
		want    string
		wantNil bool
		wantErr bool
	}{
		{name: "ok", reason: orderability.OK, wantNil: true},
		{name: "item retired", reason: orderability.ReasonItemRetired, want: DraftItemUnavailableMenuItemRetired},
		{name: "item unavailable", reason: orderability.ReasonItemUnavailable, want: DraftItemUnavailableMenuItemUnavailable},
		{name: "size retired", reason: orderability.ReasonSizeRetired, want: DraftItemUnavailableSizeRetired},
		{name: "size unavailable", reason: orderability.ReasonSizeUnavailable, want: DraftItemUnavailableSizeUnavailable},
		{name: "group retired", reason: orderability.ReasonGroupRetired, want: DraftItemUnavailableModifierGroupRetired},
		{name: "group unsatisfiable", reason: orderability.ReasonGroupUnsatisfiable, want: DraftItemUnavailableModifierGroupUnavailable},
		{name: "option not offered", reason: orderability.ReasonOptionNotOffered, want: DraftItemUnavailableModifierOptionInvalid},
		{name: "option retired", reason: orderability.ReasonOptionRetired, want: DraftItemUnavailableModifierOptionRetired},
		{name: "option unavailable", reason: orderability.ReasonOptionUnavailable, want: DraftItemUnavailableModifierOptionUnavailable},
		{name: "category retired is unmapped", reason: orderability.ReasonCategoryRetired, wantErr: true},
		{name: "pricing invalid is unmapped", reason: orderability.ReasonPricingInvalid, wantErr: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got, err := draftLineUnavailableReason(tt.reason)
			if tt.wantErr {
				require.Error(t, err)
				assert.Nil(t, got)
				return
			}
			require.NoError(t, err)
			if tt.wantNil {
				assert.Nil(t, got)
				return
			}
			require.NotNil(t, got)
			assert.Equal(t, tt.want, *got)
		})
	}
}
