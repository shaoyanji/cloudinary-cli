package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/spf13/cobra"
)

type Client struct {
	CloudName  string
	APIKey     string
	APISecret  string
	HTTPClient *http.Client
}

func NewClient(cloudName, apiKey, apiSecret string) *Client {
	return &Client{
		CloudName:  cloudName,
		APIKey:     apiKey,
		APISecret:  apiSecret,
		HTTPClient: &http.Client{Timeout: 60 * time.Second},
	}
}

func (c *Client) do(req *http.Request) ([]byte, error) {
	req.SetBasicAuth(c.APIKey, c.APISecret)
	req.Header.Set("Content-Type", "application/json")
	resp, err := c.HTTPClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("HTTP %d: %s", resp.StatusCode, bytes.TrimSpace(body))
	}
	return body, nil
}

func parseCloudinaryURL(urlStr string) (apiKey, apiSecret, cloudName string, err error) {
	if !strings.HasPrefix(urlStr, "cloudinary://") {
		err = fmt.Errorf("invalid scheme")
		return
	}
	rest := strings.TrimPrefix(urlStr, "cloudinary://")
	var userInfo, host string
	if at := strings.Index(rest, "@"); at >= 0 {
		userInfo = rest[:at]
		host = rest[at+1:]
	} else {
		err = fmt.Errorf("missing @")
		return
	}
	parts := strings.SplitN(userInfo, ":", 2)
	if len(parts) != 2 {
		err = fmt.Errorf("missing credentials")
		return
	}
	apiKey, apiSecret = parts[0], parts[1]
	cloudName = host
	if cloudName == "" {
		err = fmt.Errorf("missing cloud name")
	}
	return
}

func loadConfig() (cloudName, apiKey, apiSecret string) {
	url := os.Getenv("CLOUDINARY_URL")
	if url != "" {
		var err error
		apiKey, apiSecret, cloudName, err = parseCloudinaryURL(url)
		if err != nil {
			fmt.Fprintln(os.Stderr, "Invalid CLOUDINARY_URL:", err)
		} else {
			return cloudName, apiKey, apiSecret
		}
	}
	apiKey = os.Getenv("CLOUDINARY_API_KEY")
	apiSecret = os.Getenv("CLOUDINARY_API_SECRET")
	cloudName = os.Getenv("CLOUDINARY_CLOUD_NAME")
	return cloudName, apiKey, apiSecret
}

func main() {
	rootCmd := &cobra.Command{
		Use:   "cloudinary",
		Short: "Cloudinary CLI",
		Long:  "Command-line client for Cloudinary API",
	}

	uploadCmd := &cobra.Command{
		Use:   "upload <file|-",
		Short: "Upload an image or video",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			cloudName, apiKey, apiSecret := loadConfig()
			if apiKey == "" || apiSecret == "" || cloudName == "" {
				return fmt.Errorf("credentials not set (CLOUDINARY_URL or CLOUDINARY_API_KEY/SECRET/CLOUD_NAME)")
			}
			_ = NewClient(cloudName, apiKey, apiSecret)

			var filename string
			var r io.Reader
			if args[0] == "-" {
				filename = "stdin"
				r = os.Stdin
			} else {
				filename = filepath.Base(args[0])
				f, err := os.Open(args[0])
				if err != nil {
					return err
				}
				defer f.Close()
				r = f
			}

			// Build multipart form
			body := &bytes.Buffer{}
			writer := multipart.NewWriter(body)

			part, err := writer.CreateFormFile("file", filename)
			if err != nil {
				return err
			}
			if _, err := io.Copy(part, r); err != nil {
				return err
			}

			// Optional fields
			if folder, _ := cmd.Flags().GetString("folder"); folder != "" {
				writer.WriteField("folder", folder)
			}
			if tags, _ := cmd.Flags().GetString("tags"); tags != "" {
				writer.WriteField("tags", tags)
			}
			if trans, _ := cmd.Flags().GetString("transformation"); trans != "" {
				writer.WriteField("transformation", trans)
			}
			writer.Close()

			resourceType := "image"
			if rt, _ := cmd.Flags().GetString("resourceType"); rt != "" {
				resourceType = rt
			}
			url := fmt.Sprintf("https://api.cloudinary.com/v1_1/%s/%s/upload", cloudName, resourceType)
			req, err := http.NewRequest("POST", url, body)
			if err != nil {
				return err
			}
			req.Header.Set("Content-Type", writer.FormDataContentType())
			req.SetBasicAuth(apiKey, apiSecret)
			resp, err := http.DefaultClient.Do(req)
			if err != nil {
				return err
			}
			defer resp.Body.Close()
			respBody, err := io.ReadAll(resp.Body)
			if err != nil {
				return err
			}
			if resp.StatusCode < 200 || resp.StatusCode >= 300 {
				return fmt.Errorf("HTTP %d: %s", resp.StatusCode, bytes.TrimSpace(respBody))
			}
			var out interface{}
			json.Unmarshal(respBody, &out)
			enc := json.NewEncoder(os.Stdout)
			enc.SetIndent("", "  ")
			return enc.Encode(out)
		},
	}
	uploadCmd.Flags().String("folder", "", "Destination folder")
	uploadCmd.Flags().String("tags", "", "Comma-separated tags")
	uploadCmd.Flags().String("transformation", "", "Transformation string")
	uploadCmd.Flags().String("resourceType", "image", "Resource type: image, video, raw")

	listCmd := &cobra.Command{
		Use:   "list [--prefix <prefix>] [--maxResults <N>] [--resourceType <type>]",
		Short: "List resources",
		RunE: func(cmd *cobra.Command, args []string) error {
			cloudName, apiKey, apiSecret := loadConfig()
			if apiKey == "" || apiSecret == "" || cloudName == "" {
				return fmt.Errorf("credentials not set")
			}
			resourceType := "image"
			if rt, _ := cmd.Flags().GetString("resourceType"); rt != "" {
				resourceType = rt
			}
			base := fmt.Sprintf("https://api.cloudinary.com/v1_1/%s/resources/%s", cloudName, resourceType)
			req, err := http.NewRequest("GET", base, nil)
			if err != nil {
				return err
			}
			q := req.URL.Query()
			if prefix, _ := cmd.Flags().GetString("prefix"); prefix != "" {
				q.Set("prefix", prefix)
			}
			if max, _ := cmd.Flags().GetInt("maxResults"); max > 0 {
				q.Set("max_results", fmt.Sprintf("%d", max))
			}
			req.URL.RawQuery = q.Encode()
			req.SetBasicAuth(apiKey, apiSecret)
			resp, err := http.DefaultClient.Do(req)
			if err != nil {
				return err
			}
			defer resp.Body.Close()
			respBody, err := io.ReadAll(resp.Body)
			if err != nil {
				return err
			}
			if resp.StatusCode < 200 || resp.StatusCode >= 300 {
				return fmt.Errorf("HTTP %d: %s", resp.StatusCode, bytes.TrimSpace(respBody))
			}
			var out interface{}
			json.Unmarshal(respBody, &out)
			enc := json.NewEncoder(os.Stdout)
			enc.SetIndent("", "  ")
			return enc.Encode(out)
		},
	}
	listCmd.Flags().String("prefix", "", "Filter by public ID prefix")
	listCmd.Flags().Int("maxResults", 0, "Maximum number of results")
	listCmd.Flags().String("resourceType", "image", "Resource type: image, video, raw")

	resourceCmd := &cobra.Command{
		Use:   "resource <publicId> [--resourceType <type>]",
		Short: "Get resource metadata",
		Args:  cobra.MinimumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			cloudName, apiKey, apiSecret := loadConfig()
			if apiKey == "" || apiSecret == "" || cloudName == "" {
				return fmt.Errorf("credentials not set")
			}
			resourceType := "image"
			if rt, _ := cmd.Flags().GetString("resourceType"); rt != "" {
				resourceType = rt
			}
			base := fmt.Sprintf("https://api.cloudinary.com/v1_1/%s/resources/%s", cloudName, resourceType)
			req, err := http.NewRequest("GET", base, nil)
			if err != nil {
				return err
			}
			q := req.URL.Query()
			q.Set("public_id", args[0])
			req.URL.RawQuery = q.Encode()
			req.SetBasicAuth(apiKey, apiSecret)
			resp, err := http.DefaultClient.Do(req)
			if err != nil {
				return err
			}
			defer resp.Body.Close()
			respBody, err := io.ReadAll(resp.Body)
			if err != nil {
				return err
			}
			if resp.StatusCode < 200 || resp.StatusCode >= 300 {
				return fmt.Errorf("HTTP %d: %s", resp.StatusCode, bytes.TrimSpace(respBody))
			}
			var out interface{}
			json.Unmarshal(respBody, &out)
			enc := json.NewEncoder(os.Stdout)
			enc.SetIndent("", "  ")
			return enc.Encode(out)
		},
	}
	resourceCmd.Flags().String("resourceType", "image", "Resource type: image, video, raw")

	deleteCmd := &cobra.Command{
		Use:   "delete <publicId> [--resourceType <type>] [--invalidate <bool>]",
		Short: "Delete a resource",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			cloudName, apiKey, apiSecret := loadConfig()
			if apiKey == "" || apiSecret == "" || cloudName == "" {
				return fmt.Errorf("credentials not set")
			}
			resourceType := "image"
			if rt, _ := cmd.Flags().GetString("resourceType"); rt != "" {
				resourceType = rt
			}
			base := fmt.Sprintf("https://api.cloudinary.com/v1_1/%s/resources/%s", cloudName, resourceType)
			req, err := http.NewRequest("DELETE", base, nil)
			if err != nil {
				return err
			}
			q := req.URL.Query()
			q.Set("public_id", args[0])
			if invalidate, _ := cmd.Flags().GetBool("invalidate"); invalidate {
				q.Set("invalidate", "true")
			}
			req.URL.RawQuery = q.Encode()
			req.SetBasicAuth(apiKey, apiSecret)
			resp, err := http.DefaultClient.Do(req)
			if err != nil {
				return err
			}
			defer resp.Body.Close()
			respBody, err := io.ReadAll(resp.Body)
			if err != nil {
				return err
			}
			if resp.StatusCode < 200 || resp.StatusCode >= 300 {
				return fmt.Errorf("HTTP %d: %s", resp.StatusCode, bytes.TrimSpace(respBody))
			}
			fmt.Println(string(respBody))
			return nil
		},
	}
	deleteCmd.Flags().String("resourceType", "image", "Resource type: image, video, raw")
	deleteCmd.Flags().Bool("invalidate", false, "Invalidate CDN cache")

	transformCmd := &cobra.Command{
		Use:   "transform <publicId> <transformationString> [--resourceType <type>] [--format <fmt>]",
		Short: "Generate transformed URL",
		Args:  cobra.MinimumNArgs(2),
		RunE: func(cmd *cobra.Command, args []string) error {
			cloudName, _, _ := loadConfig()
			if cloudName == "" {
				cloudName = "res.cloudinary.com"
			}
			resourceType := "image"
			if rt, _ := cmd.Flags().GetString("resourceType"); rt != "" {
				resourceType = rt
			}
			format := ""
			if f, _ := cmd.Flags().GetString("format"); f != "" {
				format = "." + f
			}
			url := fmt.Sprintf("https://%s/%s/upload/%s/%s%s",
				cloudName, resourceType, args[1], args[0], format)
			fmt.Println(url)
			return nil
		},
	}
	transformCmd.Flags().String("resourceType", "image", "Resource type: image, video, raw")
	transformCmd.Flags().String("format", "", "Output format (e.g., jpg, png, webp)")

	rootCmd.AddCommand(uploadCmd)
	rootCmd.AddCommand(listCmd)
	rootCmd.AddCommand(resourceCmd)
	rootCmd.AddCommand(deleteCmd)
	rootCmd.AddCommand(transformCmd)

	if err := rootCmd.Execute(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}