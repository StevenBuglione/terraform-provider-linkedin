resource "linkedin_profile_configuration" "current" {
  profile_json = jsonencode({
    schema_version = 1
    headline       = "Software Engineer | Developer Infrastructure"
    about          = "I build developer infrastructure and platform systems."
    experience_descriptions = [
      {
        id          = "2845433279"
        description = "Build developer infrastructure and internal platform software."
      }
    ]
    notify_network = false
  })
}

output "profile_update_result" {
  value = jsondecode(linkedin_profile_configuration.current.last_applied_json)
}
