package crypto

import (
	"bytes"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/hex"
	"testing"
)

func TestBlob(t *testing.T) {
	kek := make([]byte, 32)
	for _, size := range []int{0, 1, 1020, 1021, 5000} {
		data := bytes.Repeat([]byte{7}, size)
		sealed, err := EncryptBlob(data, kek, "a")
		if err != nil {
			t.Fatal(err)
		}
		// nonce + tag
		if (len(sealed)-28)%1024 != 0 {
			t.Fatalf("%d bytes are not padded: %d", size, len(sealed))
		}
		got, err := DecryptBlob(sealed, kek, "a")
		if err != nil || !bytes.Equal(got, data) {
			t.Fatalf("round trip of %d bytes: %v", size, err)
		}
		if _, err := DecryptBlob(sealed, kek, "b"); err == nil {
			t.Fatal("a blob opened under another id")
		}
	}
}

// The same vectors are in the app's test/vault_crypto_test.dart.
func TestVectors(t *testing.T) {
	kek := make([]byte, 32)
	for i := range kek {
		kek[i] = byte(i)
	}
	sum := sha256.Sum256([]byte("original"))
	if id := PhotoID(kek, sum[:]); id != "2a458358-0618-83c0-907b-cba2f06437f2" {
		t.Fatalf("photo id %s", id)
	}

	blob, _ := hex.DecodeString("" +
		"0d050db31f75d163e0ad59a3dca20cb85279a0f7e2cbef814038714d645f8fd3" +
		"6c5efc9c4b14c643797dcb5e98f5c4e83357de2c16cb5acc770f602293611935" +
		"ebf8105ff3a4a5cd94e902c3ac334982bb85f3540d3bfc04f4a5feefda3eaed1" +
		"c9777048ee80002a54df642494cda21f01f52466e1436c73956a20ffa30786a3" +
		"e7c719428e478c3a32f774b7bfb505409e85e8740a890352d6bfb2e0fbb5ef7c" +
		"fc924c5a27fddedb455e79f0491b8f2812473b451555ac98bd2d6acc41ad89c7" +
		"889c18b43ba57ad445164c5137c09116313122aaf43f600f701131aec533a087" +
		"43b902c0f2f590c3938d9b2aac9cb1570772da8d0f4d7a137f8c416d32373ce3" +
		"26870e0ec8da3ee39f854ffc1b2cc8556741fc01e4efcde7a55d048b9cd4e0ce" +
		"6e32eba217015708783f2a2844126f8e1695121c43b4d4061a7e6b6cb1aa03cd" +
		"29ec7c83101e3c56ccbad3d6886748425d7442cd8b3b205e4b76897ad120560b" +
		"db5515401400a87f5af9bea82ee73707eff430608e97ba4a6ffcf4da1e5e83f0" +
		"22f121f2ed8c0fc2135f665b96f5e3c37cd61fcc0e4a13a24e809f28b223eee8" +
		"087a89f7948d3680271efb6e8df8b860a24d7e796b490f3e9064eb2ac3b68a9f" +
		"98cde57a1fb8e23237004bf6ec77ad008d209ae0442819913964a6b9d01b1f12" +
		"c899c83103da6674cd8cbf5d7d0d36c39bd28c0757d485204982fe87b66e0e28" +
		"791ed718ceb0c9eac47a6c1da4bd362b0bd456345995caed765489c40f75d3e5" +
		"4ce63b0eee7e6b5c57599ed23ee9ffeacc38c1fb0af1233a94c25c08ae2ee889" +
		"5b2a2ea954f88b339d802abefd2722ab1e67bf15be6566af837099f4a1184b03" +
		"84c5f466d92ed9832eaa651edc0135724dc2a05b90c275b853311cb08facaaa3" +
		"932fce916f5fc1920481c6f14147e8721709fa45e02d7ff7573c77ae986e9c0c" +
		"f9295e34254c9a88994de15a4c48817a374aa3c0a82492874b8296fc6ab95d66" +
		"9305f0236c1bccae1fe723c3e879e6bb84796bb53fdc26a6949df3c659ec3dc0" +
		"69252332b20a03c1d1d3ccd443b33345634cff8a91a102b783ddc8eb4faa252e" +
		"31ef3016e6ac59b0a8c65a95bbaf3c6a08783858213e9ef8bdb08b0ad745f607" +
		"52d1ec28cd51f6a437a2d7843530042c359bee7dd8f72f0bf9e0c8ddc615c907" +
		"108f384044841149e9d38e3501abd82dcf557daf882b9d9c9069cd5be3bc757f" +
		"7ec314c238afde5e4549f51b47258a64954a778106ff3e447b82f1ec01cdb865" +
		"c73b2909c949249f7693f990d5a0f0f1203d4b3817fa271eddb943a374ca82fc" +
		"5a7eed1ad69f21ae62b6b6a3d81ee917391965658e870329087d0e5be9d402a0" +
		"16a0c36a8db1cb3e68208992a86f1bf68568d460fcbb09663d85a2bae239f740" +
		"0cce3bbb785361bc998131c55ba9e6c93d4026df55affea86a62879442fad08d" +
		"9990d55c88624e91606973e389e5b98ee09bbd4fc5684ad01b3ab4cb")
	data, err := DecryptBlob(blob, kek, "4dbc0b66-2b90-83db-929d-495b843ece6a")
	if err != nil || string(data) != "hello blob" {
		t.Fatalf("blob: %q %v", data, err)
	}
	file, _ := hex.DecodeString("82bd444f7085c24c6012aee9363f0e00e9b0117c73945bd1981c5a3bbfb73ea6531c750b25f3")
	data, err = OpenGCM(file, kek, []byte("11111111-2222-4333-8444-555555555555"))
	if err != nil || string(data) != "hello file" {
		t.Fatalf("file: %q %v", data, err)
	}
}

// The app signs the same: test/vault_crypto_test.dart.
func TestLoginVector(t *testing.T) {
	kek := make([]byte, 32)
	for i := range kek {
		kek[i] = byte(i)
	}
	signature := ed25519.Sign(LoginKey(kek), LoginMessage([]byte("nonce"), []byte("cert")))
	if got := hex.EncodeToString(signature); got != "5cab9530c29031afff572e93b7bb8f6adb9b8a3b09a5b4d7e88a2782780ecf015a54b4fd047e599f6e0fb5dc3a4d17ac38473b6afdbcabe70cdfeff98a33090a" {
		t.Fatalf("signature %s", got)
	}
}
