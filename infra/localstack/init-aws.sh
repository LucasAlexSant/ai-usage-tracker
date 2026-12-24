#!/bin/bash
# Executado pelo LocalStack quando ele fica pronto. Cria a tabela da aplicação.
set -euo pipefail

awslocal dynamodb create-table \
  --table-name "$TABLE_NAME" \
  --attribute-definitions AttributeName=pk,AttributeType=S AttributeName=sk,AttributeType=S \
  --key-schema AttributeName=pk,KeyType=HASH AttributeName=sk,KeyType=RANGE \
  --billing-mode PAY_PER_REQUEST

awslocal dynamodb wait table-exists --table-name "$TABLE_NAME"
