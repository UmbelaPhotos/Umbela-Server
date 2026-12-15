# crypto

The cryptographic primitives of Umbela. Every other package encrypts and derives keys through these functions; none uses `crypto/aes` or `argon2` directly.

| File | What it does |
|---|---|
| `argon2.go` | `DeriveKEK`: username + password + salt → 32-byte KEK with Argon2id (`t=3`, `m=64 MiB`, `p=4`). |
| `aes.go` | `EncryptGCM` / `DecryptGCM`: AES-256-GCM with a random 12-byte nonce prepended to the output. |
| `random_bytes.go` | `RandomBytes` from `crypto/rand`, used for the salt, the SK and the nonces. |
| `sha256.go` | `ComputeSHA256` of a file (duplicate detection) and `HashText` (HMAC-SHA256). |
| `clean_bytes.go` | `CleanBytes` overwrites secrets with zeros once they are no longer needed. |

`DeriveKEK` builds its input as `u32be(len(user)) || user || u32be(len(pass)) || pass`, with the username NFKC normalized and case folded and the password NFKC normalized. The lengths keep `("ab", "c")` and `("a", "bc")` apart. The app repeats the same steps in `lib/core/security/kek_deriver.dart`, checked against a test vector in its `test/security_test.dart`: **any change here breaks every existing Vault and the pairing with the app.**

`EncryptGCM` loads the whole input in memory, which is fine for photos but not for large files such as videos.

`SealGCM` and `OpenGCM` also authenticate a name that is not stored. The rows and files of the library use them with their id or file name, and `blob.go` pads each row to a multiple of 1 KB and derives the photo ids. The app has the same format in `lib/core/crypto/vault_crypto.dart`, checked with the same test vectors.

How the keys are chained is explained in [docs/security.md](../../docs/security.md).
