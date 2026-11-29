package main

import (
	"context"
	"fmt"
	"log"
	"time"
	"webrtc-log-analyzer/internal/config"
	"webrtc-log-analyzer/internal/core/parser"
	"webrtc-log-analyzer/internal/core/scorer"
	"webrtc-log-analyzer/internal/db"
)

func main() {
	cfg := config.LoadConfig()
	bucket := "rtc-logs"
	log.Printf("[Runner] Starting analyzer (env=%s endpoint=%s bucket=%s)", cfg.AppEnv, cfg.S3Endpoint, bucket)

	client, err := db.NewMinIOClient(cfg)
	if err != nil {
		log.Fatalf("[Runner] Failed to initialize MinIO client: %v", err)
	}

	objs := []string{
		"samples/a.log",
		"samples/example.log",
	}

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	if err := client.EnsureBucket(ctx, bucket); err != nil {
		log.Fatalf("[Runner] Failed to ensure bucket %s: %v", bucket, err)
	}
	log.Printf("[Runner] Bucket %s ready, processing %d object(s)", bucket, len(objs))

	registry := scorer.NewDefaultRegistry()

	for _, obj := range objs {
		log.Printf("[Runner] Processing object: %s/%s", bucket, obj)
		objectReader, err := client.GetObjectStream(ctx, bucket, obj)
		if err != nil {
			log.Printf("[Runner] Failed to get object %s: %v", obj, err)
			continue
		}

		parse := parser.NewStreaming()
		result, err := parse.StreamingLog(ctx, objectReader)
		_ = objectReader.Close()
		if err != nil {
			log.Printf("[Runner] Failed to analyze %s: %v", obj, err)
			continue
		}

		comp, err := registry.CompareFormulas(result)
		if err != nil {
			log.Printf("[Runner] Failed to score %s: %v", obj, err)
			continue
		}

		fmt.Print(scorer.FormatComparisonLog(obj, result, comp))
	}

}
