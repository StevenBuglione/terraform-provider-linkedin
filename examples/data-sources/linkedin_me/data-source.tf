data "linkedin_me" "current" {}

output "linkedin_person_urn" {
  value = data.linkedin_me.current.person_urn
}

