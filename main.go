package main

import (
	"context"
	"fmt"
	"math/rand"
	"sync"
	"time"

	"github.com/eiannone/keyboard"
)

const (
	width  = 30
	height = 12
)

type Position struct {
	X int
	Y int
}

type GameState struct {
	Player   Position
	Zombies  []Position
	Score    int
	GameOver bool
	Message  string
}

type Command int

const (
	CommandUp Command = iota
	CommandDown
	CommandLeft
	CommandRight
	CommandQuit
)

type ZombieMove struct {
	ID       int
	Position Position
}

func main() {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	err := keyboard.Open()
	if err != nil {
		fmt.Println("Erro ao abrir teclado:", err)
		return
	}

	var closeKeyboardOnce sync.Once
	closeKeyboard := func() {
		closeKeyboardOnce.Do(func() {
			keyboard.Close()
		})
	}
	defer closeKeyboard()

	go func() {
		<-ctx.Done()
		closeKeyboard()
	}()

	fmt.Print("\033[?25l")
	defer fmt.Print("\033[?25h")

	fmt.Print("\033[2J\033[H")

	inputCh := make(chan Command, 10)
	zombieCh := make(chan ZombieMove, 10)
	renderCh := make(chan GameState, 1)

	var wg sync.WaitGroup

	initialState := GameState{
		Player: Position{X: width / 2, Y: height / 2},
		Zombies: []Position{
			{X: 2, Y: 2},
			{X: width - 3, Y: 2},
			{X: width / 2, Y: height - 3},
		},
		Score:    0,
		GameOver: false,
	}

	wg.Add(1)
	go inputLoop(ctx, inputCh, &wg)

	wg.Add(1)
	go gameLoop(ctx, cancel, initialState, inputCh, zombieCh, renderCh, &wg)

	wg.Add(1)
	go zombieLoop(ctx, 0, initialState.Zombies[0], zombieCh, 500*time.Millisecond, &wg)

	wg.Add(1)
	go zombieLoop(ctx, 1, initialState.Zombies[1], zombieCh, 650*time.Millisecond, &wg)

	wg.Add(1)
	go zombieLoop(ctx, 2, initialState.Zombies[2], zombieCh, 800*time.Millisecond, &wg)

	wg.Add(1)
	go renderLoop(ctx, renderCh, &wg)

	wg.Wait()

	fmt.Println("\nJogo encerrado com sucesso.")
}

func inputLoop(ctx context.Context, inputCh chan<- Command, wg *sync.WaitGroup) {
	defer wg.Done()

	for {
		select {
		case <-ctx.Done():
			return

		default:
			key, specialKey, err := keyboard.GetKey()
			if err != nil {
				return
			}

			var command Command
			validCommand := true

			switch {
			case key == 'w' || key == 'W':
				command = CommandUp

			case key == 's' || key == 'S':
				command = CommandDown

			case key == 'a' || key == 'A':
				command = CommandLeft

			case key == 'd' || key == 'D':
				command = CommandRight

			case key == 'q' || key == 'Q' || specialKey == keyboard.KeyEsc || specialKey == keyboard.KeyCtrlC:
				command = CommandQuit

			default:
				validCommand = false
			}

			if validCommand {
				select {
				case inputCh <- command:
				case <-ctx.Done():
					return
				}
			}
		}
	}
}

func gameLoop(
	ctx context.Context,
	cancel context.CancelFunc,
	state GameState,
	inputCh <-chan Command,
	zombieCh <-chan ZombieMove,
	renderCh chan<- GameState,
	wg *sync.WaitGroup,
) {
	defer wg.Done()

	ticker := time.NewTicker(300 * time.Millisecond)
	defer ticker.Stop()

	sendRender(ctx, renderCh, state)

	for {
		select {
		case input := <-inputCh:
			switch input {
			case CommandUp:
				state.Player.Y--

			case CommandDown:
				state.Player.Y++

			case CommandLeft:
				state.Player.X--

			case CommandRight:
				state.Player.X++

			case CommandQuit:
				state.GameOver = true
				state.Message = "Você saiu do jogo."
				sendRender(ctx, renderCh, state)
				cancel()
				return
			}

			limitPosition(&state.Player)

			if checkCollision(state.Player, state.Zombies) {
				state.GameOver = true
				state.Message = "GAME OVER! Um zumbi encostou em você."
				sendRender(ctx, renderCh, state)
				cancel()
				return
			}

			sendRender(ctx, renderCh, state)

		case move := <-zombieCh:
			if move.ID >= 0 && move.ID < len(state.Zombies) {
				state.Zombies[move.ID] = move.Position
			}

			if checkCollision(state.Player, state.Zombies) {
				state.GameOver = true
				state.Message = "GAME OVER! Um zumbi encostou em você."
				sendRender(ctx, renderCh, state)
				cancel()
				return
			}

			sendRender(ctx, renderCh, state)

		case <-ticker.C:
			state.Score++
			sendRender(ctx, renderCh, state)

		case <-ctx.Done():
			return
		}
	}
}

func zombieLoop(
	ctx context.Context,
	id int,
	position Position,
	zombieCh chan<- ZombieMove,
	speed time.Duration,
	wg *sync.WaitGroup,
) {
	defer wg.Done()

	randomGenerator := rand.New(rand.NewSource(time.Now().UnixNano() + int64(id)))

	ticker := time.NewTicker(speed)
	defer ticker.Stop()

	for {
		select {
		case <-ticker.C:
			position = moveZombieRandomly(position, randomGenerator)

			select {
			case zombieCh <- ZombieMove{ID: id, Position: position}:
			case <-ctx.Done():
				return
			}

		case <-ctx.Done():
			return
		}
	}
}

func renderLoop(ctx context.Context, renderCh <-chan GameState, wg *sync.WaitGroup) {
	defer wg.Done()

	for {
		select {
		case state := <-renderCh:
			render(state)

		case <-ctx.Done():
			select {
			case state := <-renderCh:
				render(state)
			default:
			}
			return
		}
	}
}

func moveZombieRandomly(position Position, randomGenerator *rand.Rand) Position {
	direction := randomGenerator.Intn(4)

	switch direction {
	case 0:
		position.Y--
	case 1:
		position.Y++
	case 2:
		position.X--
	case 3:
		position.X++
	}

	limitPosition(&position)

	return position
}

func limitPosition(position *Position) {
	if position.X < 1 {
		position.X = 1
	}

	if position.X > width-2 {
		position.X = width - 2
	}

	if position.Y < 1 {
		position.Y = 1
	}

	if position.Y > height-2 {
		position.Y = height - 2
	}
}

func checkCollision(player Position, zombies []Position) bool {
	for _, zombie := range zombies {
		if player.X == zombie.X && player.Y == zombie.Y {
			return true
		}
	}

	return false
}

func sendRender(ctx context.Context, renderCh chan<- GameState, state GameState) {
	stateCopy := copyState(state)

	select {
	case renderCh <- stateCopy:
	case <-ctx.Done():
		return
	}
}

func copyState(state GameState) GameState {
	zombiesCopy := make([]Position, len(state.Zombies))
	copy(zombiesCopy, state.Zombies)

	return GameState{
		Player:   state.Player,
		Zombies:  zombiesCopy,
		Score:    state.Score,
		GameOver: state.GameOver,
		Message:  state.Message,
	}
}

func render(state GameState) {
	fmt.Print("\033[H")

	board := make([][]rune, height)

	for y := 0; y < height; y++ {
		board[y] = make([]rune, width)

		for x := 0; x < width; x++ {
			if y == 0 || y == height-1 || x == 0 || x == width-1 {
				board[y][x] = '#'
			} else {
				board[y][x] = ' '
			}
		}
	}

	board[state.Player.Y][state.Player.X] = 'P'

	for _, zombie := range state.Zombies {
		board[zombie.Y][zombie.X] = 'Z'
	}

	fmt.Println("FUJA DOS ZUMBIS")
	fmt.Println("Use W A S D para mover | Q ou ESC para sair")
	fmt.Println("Pontuação:", state.Score)
	fmt.Println("Zumbis:", len(state.Zombies))
	fmt.Println()

	for y := 0; y < height; y++ {
		for x := 0; x < width; x++ {
			fmt.Print(string(board[y][x]))
		}
		fmt.Println()
	}

	if state.GameOver {
		fmt.Println()
		fmt.Println(state.Message)
	} else {
		fmt.Println()
		fmt.Println("                                      ")
	}
}