data "linkedin_profile" "current" {
  sections = ["experience", "education", "skills"]
}

output "profile_json" {
  value = jsondecode(data.linkedin_profile.current.result_json)
}

