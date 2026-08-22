package provisioning

import "testing"

func TestDecideAction(t *testing.T) {
	const fpA = "fingerprint-a"
	const fpB = "fingerprint-b"

	tests := []struct {
		name         string
		existing     *RunMarker
		running      bool
		requestReuse bool
		fingerprint  string
		want         provisionAction
	}{
		{
			name:         "no marker at all",
			existing:     nil,
			running:      false,
			requestReuse: false,
			fingerprint:  fpA,
			want:         actionFreshProvision,
		},
		{
			name:         "marker exists but containers not running",
			existing:     &RunMarker{Mode: ModeShared, GraphFingerprint: fpA},
			running:      false,
			requestReuse: true,
			fingerprint:  fpA,
			want:         actionFreshProvision,
		},
		{
			name:         "isolated requested, isolated already running",
			existing:     &RunMarker{Mode: ModeIsolated},
			running:      true,
			requestReuse: false,
			fingerprint:  fpA,
			want:         actionRefuseAlreadyRunning,
		},
		{
			name:         "shared requested, isolated already running",
			existing:     &RunMarker{Mode: ModeIsolated},
			running:      true,
			requestReuse: true,
			fingerprint:  fpA,
			want:         actionRefuseModeConflict,
		},
		{
			name:         "isolated requested, shared already running",
			existing:     &RunMarker{Mode: ModeShared, GraphFingerprint: fpA},
			running:      true,
			requestReuse: false,
			fingerprint:  fpA,
			want:         actionRefuseModeConflict,
		},
		{
			name:         "shared requested, matching fingerprint, still running",
			existing:     &RunMarker{Mode: ModeShared, GraphFingerprint: fpA},
			running:      true,
			requestReuse: true,
			fingerprint:  fpA,
			want:         actionReuseAsIs,
		},
		{
			name:         "shared requested, graph changed since creation",
			existing:     &RunMarker{Mode: ModeShared, GraphFingerprint: fpA},
			running:      true,
			requestReuse: true,
			fingerprint:  fpB,
			want:         actionRecreateShared,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := decideAction(tt.existing, tt.running, tt.requestReuse, tt.fingerprint)
			if got != tt.want {
				t.Errorf("decideAction() = %v, want %v", got, tt.want)
			}
		})
	}
}
