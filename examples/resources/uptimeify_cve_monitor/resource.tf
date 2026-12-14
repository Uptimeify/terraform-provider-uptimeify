data "uptimeify_customer" "shop" {
  name = "Example Shop GmbH"
}

# Product slugs and branches come from the data source uptimeify_cve_products.
resource "uptimeify_cve_monitor" "this" {
  customer_id = data.uptimeify_customer.shop.id
  name        = "Shop: software vulnerabilities"

  digest_interval        = "weekly"
  digest_weekday         = 1
  digest_hour            = 8
  digest_timezone        = "Europe/Berlin"
  immediate_min_severity = "critical"
  immediate_on_kev       = true

  entry {
    product_slug = "php"
    branch       = "8.4"
    versions     = ["8.4.3", "8.4.5"]
    min_severity = "medium"
  }

  entry {
    product_slug = "nginx"
  }

  entry {
    product_slug = "debian"
    branch       = "13"
  }
}
