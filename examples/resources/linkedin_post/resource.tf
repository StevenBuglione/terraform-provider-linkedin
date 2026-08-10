resource "linkedin_post" "announcement" {
  commentary = "Shipping a Terraform provider for LinkedIn."
  visibility = "PUBLIC"
}

output "post_urn" {
  value = linkedin_post.announcement.id
}

