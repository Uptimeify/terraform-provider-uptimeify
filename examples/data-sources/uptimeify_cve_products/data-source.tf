data "uptimeify_cve_products" "php" {
  search = "php"
}

output "php_branches" {
  value = [for b in data.uptimeify_cve_products.php.products[0].branches : b.key]
}
