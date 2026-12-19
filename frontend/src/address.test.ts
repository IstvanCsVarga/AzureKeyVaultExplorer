import { expect, test } from "vitest";
import { address } from "./address";
import { Kind } from "./api";

const version = "0123456789abcdef".repeat(2);

test("addresses that Azure and its users write", () => {
  const secret = { kind: Kind.Secret, name: "db-password", version: "" };
  for (const [text, want] of [
    ["https://payments-prod.vault.azure.net/", { vault: "payments-prod" }],
    ["https://payments-prod.vault.azure.net", { vault: "payments-prod" }],
    ["payments-prod.vault.azure.net", { vault: "payments-prod" }],
    ["https://Payments-Prod.vault.azure.net:443/secrets/db-password", { vault: "payments-prod", item: secret }],
    [" https://payments-prod.vault.azure.net/secrets/db-password/\n", { vault: "payments-prod", item: secret }],
    [`https://payments-prod.vault.azure.net/secrets/db-password/${version}`, { vault: "payments-prod", item: { ...secret, version } }],
    [`https://payments-prod.vault.azure.net/keys/signing/${version}`, { vault: "payments-prod", item: { kind: Kind.Key, name: "signing", version } }],
    ["https://payments-prod.vault.azure.net/certificates/pay", { vault: "payments-prod", item: { kind: Kind.Certificate, name: "pay", version: "" } }],
    ["https://payments-prod.vault.azure.net/secrets/db-password/?api-version=7.6", { vault: "payments-prod", item: secret }],
    ["@Microsoft.KeyVault(SecretUri=https://payments-prod.vault.azure.net/secrets/db-password/)", { vault: "payments-prod", item: secret }],
    ['"keyVaultUrl": "https://payments-prod.vault.azure.net/secrets/db-password",', { vault: "payments-prod", item: secret }],
  ] as const) {
    expect(address(text), text).toEqual(want);
  }
});

// What looks like one but leads somewhere else must not open a vault.
test("what is not the address of a vault or an item", () => {
  for (const text of [
    "",
    "payments-prod",
    "https://payments-prod.vault.azure.net.example.com/secrets/db-password",
    "https://payments-prod.vault.azure.net@example.com/secrets/db-password",
    "https://ada@payments-prod.vault.azure.net/secrets/db-password",
    "https://more.payments-prod.vault.azure.net/secrets/db-password",
    "https://payments-prod.vault.azure.net:8443/secrets/db-password",
    "https://payments-prod.vault.azure.cn/secrets/db-password",
    "https://a--b.vault.azure.net/",
    "https://1password.vault.azure.net/",
    "https://payments-prod.vault.azure.net/secrets",
    "https://payments-prod.vault.azure.net/deletedsecrets/db-password",
    "https://payments-prod.vault.azure.net/secrets/db_password",
    "https://payments-prod.vault.azure.net/secrets/db%2Dpassword",
    "https://payments-prod.vault.azure.net/secrets/db-password/latest",
    `https://payments-prod.vault.azure.net/secrets/db-password/${version}/more`,
    "https://payments-prod.vault.azure.net/secrets/../keys/signing",
    `https://payments-prod.vault.azure.net/secrets/${"x".repeat(128)}`,
  ]) {
    expect(address(text), text).toBeNull();
  }
});

// a trial, never merged
