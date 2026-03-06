Performs automated searches to GitHub using keywords to find organizations. 

1. Clone 

```
https://github.com/JsphByd/github_org_scanner.git
```

2. Add your keywords to the keywords.txt file. Ensure that it is newline delimited.

3. Run using:
```
./github_org_getter
```

The script will make searches until it hits GitHub's search rate limit, at which point it will sleep until it can send another request. 
For large keyword lists, searches may take upwards of an hour or more. 


For best results, export a GitHub PAT to a environment variable.

```
export GITHUB_TOKEN=[YOUR GitHub PAT]
```
