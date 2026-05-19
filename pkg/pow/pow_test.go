package pow

import (
	"testing"
)

func TestProofOfWork(t *testing.T) {
	pow := New(2)
	resource := "alice@localhost"

	t.Run("GenerateAndVerify", func(t *testing.T) {
		proof := pow.Generate(resource)
		if proof == "" {
			t.Fatal("Failed to generate proof")
		}

		if !pow.Verify(proof, resource) {
			t.Errorf("Failed to verify valid proof: %s", proof)
		}
	})

	t.Run("InvalidResource", func(t *testing.T) {
		proof := pow.Generate(resource)
		if pow.Verify(proof, "bob@localhost") {
			t.Error("Verified proof for wrong resource")
		}
	})

	t.Run("TamperedProof", func(t *testing.T) {
		proof := pow.Generate(resource)
		tampered := "1" + proof[1:]
		if pow.Verify(tampered, resource) {
			t.Error("Verified tampered proof")
		}
	})
}
