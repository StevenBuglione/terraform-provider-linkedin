data "linkedin_mcp_data" "remote_jobs" {
  tool = "search_jobs"
  arguments_json = jsonencode({
    keywords = "terraform provider engineer"
    location = "Remote"
  })
}

output "jobs_json" {
  value = jsondecode(data.linkedin_mcp_data.remote_jobs.result_json)
}

