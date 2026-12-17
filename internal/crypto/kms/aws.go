// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package kms

import (
	"context"
	"errors"
	"fmt"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/config"
	awskms "github.com/aws/aws-sdk-go-v2/service/kms"

	"github.com/AxelBroberg/kpivia/internal/crypto"
)

// awsKMS wraps data keys with an AWS KMS key (Encrypt/Decrypt on the 32-byte
// data key). Credentials come from the AWS default chain (environment, shared
// config, IRSA, instance or task role). KMS decrypts under any version of key
// material, so automatic rotation in AWS needs no action here.
type awsKMS struct {
	id, keyARN string
	client     *awskms.Client
}

// encryptionContext binds ciphertexts to Kpivia's use, and shows in CloudTrail.
var encryptionContext = map[string]string{"kpivia": "dek-v1"}

func newAWS(ctx context.Context, e Entry) (*awsKMS, error) {
	if e.KeyARN == "" {
		return nil, errors.New("awskms needs key_arn")
	}
	opts := []func(*config.LoadOptions) error{}
	if e.Region != "" {
		opts = append(opts, config.WithRegion(e.Region))
	}
	cfg, err := config.LoadDefaultConfig(ctx, opts...)
	if err != nil {
		return nil, fmt.Errorf("load AWS configuration: %w", err)
	}
	if cfg.Region == "" {
		return nil, errors.New("awskms needs region (or AWS_REGION)")
	}
	if e.Endpoint != "" {
		if err := requireHTTPS(e.Endpoint, "endpoint"); err != nil {
			return nil, err
		}
	}
	client := awskms.NewFromConfig(cfg, func(o *awskms.Options) {
		if e.Endpoint != "" {
			o.BaseEndpoint = aws.String(e.Endpoint)
		}
	})
	return &awsKMS{id: e.ID, keyARN: e.KeyARN, client: client}, nil
}

func (a *awsKMS) ActiveKeyID() string { return a.id }

func (a *awsKMS) Wrap(ctx context.Context, dek []byte) (string, []byte, error) {
	out, err := a.client.Encrypt(ctx, &awskms.EncryptInput{KeyId: &a.keyARN, Plaintext: dek, EncryptionContext: encryptionContext})
	if err != nil {
		return "", nil, fmt.Errorf("aws kms encrypt: %w", err)
	}
	return a.id, out.CiphertextBlob, nil
}

func (a *awsKMS) Unwrap(ctx context.Context, keyID string, wrapped []byte) ([]byte, error) {
	if keyID != a.id {
		return nil, crypto.ErrUnknownKey
	}
	// KeyId is given so that a blob made under another key is refused.
	out, err := a.client.Decrypt(ctx, &awskms.DecryptInput{KeyId: &a.keyARN, CiphertextBlob: wrapped, EncryptionContext: encryptionContext})
	if err != nil {
		return nil, fmt.Errorf("aws kms decrypt: %w", err)
	}
	if len(out.Plaintext) != crypto.KeySize {
		return nil, crypto.ErrDecrypt
	}
	return out.Plaintext, nil
}
