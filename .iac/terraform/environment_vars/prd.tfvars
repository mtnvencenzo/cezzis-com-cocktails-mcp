environment      = "prd"
postgres_db      = "cezzis-cocktailsmcp-db-prd"
postgres_port    = "5432"
postgres_use_tls = true
allowed_origins = [
  "https://www.cezzis.com",
  "https://cezzis.com",
  "http://localhost:4000",
  "https://localhost:4001"
]
app_url = "https://www.cezzis.com"

# OAuth (identity provider) Configuration
oauth_provider              = "Auth0" # Auth0 until the cutover to Zitadel
oauth_domain                = "login.cezzis.com"
oauth_accounts_api_audience = "https://cezzis-accounts-api"
oauth_native_client_id      = "6pNnUIHVbyakv27TtICiLyAQbXYxNjOQ"
oauth_scopes                = "openid offline_access profile email read:owned-account write:owned-account"
exposed_port                = "8080"