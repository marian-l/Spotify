package main

import (
	"bytes"
	"context"
	"encoding/csv"
	"fmt"
	"io"
	"log"
	"os"
	"strings"
	"time"

	"math/rand"
	// "math/rand/v2"
	// "crypto/rand"
	"net/http"

	"github.com/joho/godotenv"
	spotifyauth "github.com/zmb3/spotify/v2/auth"

	"github.com/zmb3/spotify/v2"
)

var letters = []rune("abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ123456789")

func randSeq(n int) string {
	b := make([]rune, n)
	for i := range b {
		b[i] = letters[rand.Intn(len(letters))]
	}
	return string(b)
}

var (
	err   = godotenv.Load()
	auth  = spotifyauth.New(spotifyauth.WithRedirectURL(redirectURI), spotifyauth.WithScopes(spotifyauth.ScopePlaylistModifyPublic))
	ch    = make(chan *spotify.Client)
	state = randSeq(22)
)

const redirectURI = "http://127.0.0.1:8000/callback"

func main() {
	if err != nil {
		log.Fatal(err)
		return
	}

	fmt.Println(os.Getenv("SPOTIFY_ID"))
	fmt.Println(os.Getenv("SPOTIFY_SECRET"))
	fmt.Println(os.Getwd())

	// first start an HTTP server
	http.HandleFunc("/callback", completeAuth)
	http.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		log.Println("Got request for:", r.URL.String())
	})
	go func() {
		err := http.ListenAndServe("127.0.0.1:8000", nil)
		if err != nil {
			log.Fatal(err)
		}
	}()

	url := auth.AuthURL(state)
	fmt.Println("Please log in to Spotify by visiting the following page in your browser:", url)

	// wait for auth to complete
	client := <-ch

	var buffer bytes.Buffer

	contents, err := os.ReadFile("bands.txt")
	if err != nil {
		log.Fatal("Bands-Datei konnte nicht gelesen werden")
		return
	}

	buffer.Write(contents)
	contentString := buffer.String()
	buffer.Truncate(0)

	r := csv.NewReader(strings.NewReader(contentString))

	var records []string

	for {
		record, err := r.Read()
		if err == io.EOF {
			break
		}

		if err != nil {
			log.Fatal(err)
		}

		records = append(records, record[0])
	}

	fmt.Println(records)
	var artistIDs []spotify.ID

	for _, record := range records {
		// alle 50 verarbeiteten Ergebnisse für 30 Sekunden pausieren aufgrund des Rate Limitings
		time.Sleep(time.Duration(500) * time.Millisecond)

		// var res spotify.SearchResult
		result, err := client.Search(context.Background(), record, spotify.SearchTypeArtist)
		if err != nil {
			log.Fatal(err)
		}
		fmt.Println("erstes Suchresultat (ID des Künstlers): " + result.Artists.Artists[0].ID)

		// IDs einer Liste hinzufügen
		artistIDs = append(artistIDs, result.Artists.Artists[0].ID)
	}

	fmt.Println(artistIDs)

	var topTracks []spotify.FullTrack
	for _, artist := range artistIDs {
		// alle 50 verarbeiteten Ergebnisse für 30 Sekunden pausieren aufgrund des Rate Limitings
		time.Sleep(time.Duration(500) * time.Millisecond)

		fmt.Println("Verarbeite: " + artist)

		artistsTopTracks, err := client.GetArtistsTopTracks(context.Background(), artist, "GE")
		if err != nil {
			log.Fatal(err)
		}

		fmt.Println(artistsTopTracks)

		// Top Tracks in Liste speichern
		topTracks = append(topTracks, artistsTopTracks...)
	}

	fmt.Println("Alle Top Tracks:")
	fmt.Println(topTracks)

	var trackIds []spotify.ID
	// var snapshotID string

	for _, track := range topTracks {
		if len(trackIds) < 100 {
			trackIds = append(trackIds, track.ID)
			continue
		}

		fmt.Println("Verarbeite Tracks: ")
		fmt.Println(trackIds)

		// alle 100 verarbeiteten Ergebnisse für 30 Sekunden pausieren aufgrund des Rate Limitings
		time.Sleep(time.Duration(1) * time.Second)

		_, err = client.AddTracksToPlaylist(context.Background(), "your-playlist-id", trackIds...)

		if err != nil {
			log.Fatal(err)
		}

		trackIds = []spotify.ID{}
	}

}

func completeAuth(w http.ResponseWriter, r *http.Request) {
	tok, err := auth.Token(r.Context(), state, r)
	if err != nil {
		http.Error(w, "Couldn't get token", http.StatusForbidden)
		log.Fatal(err)
	}
	if st := r.FormValue("state"); st != state {
		http.NotFound(w, r)
		log.Fatalf("State mismatch: %s != %s\n", st, state)
	}

	// use the token to get an authenticated client
	client := spotify.New(auth.Client(r.Context(), tok))
	fmt.Fprintf(w, "Login Completed!")
	ch <- client
}