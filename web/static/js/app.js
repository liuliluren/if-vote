// Voting Application JavaScript
const API_BASE = '/api';
let currentUserId = localStorage.getItem('voter_id') || '';
let currentVote = null;
let eventSource = null;

// Initialize on page load
document.addEventListener('DOMContentLoaded', () => {
    // Check if user is logged in
    if (!currentUserId) {
        window.location.href = '/login';
        return;
    }

    // Display current user in the top bar
    document.getElementById('whoamiDisplay').textContent = currentUserId;

    // Load data
    loadTopics();
    loadResults();
    connectSSE();
});

// Handle logout
function handleLogout() {
    // Close SSE connection
    if (eventSource) {
        eventSource.close();
        eventSource = null;
    }
    // Clear stored user ID
    localStorage.removeItem('voter_id');
    currentUserId = '';
    currentVote = null;
    // Redirect to login page
    window.location.href = '/login';
}

// Connect to SSE stream for real-time result updates
function connectSSE() {
    // Close existing connection if any
    if (eventSource) {
        eventSource.close();
    }

    eventSource = new EventSource(`${API_BASE}/results/stream`);

    eventSource.onmessage = function(event) {
        try {
            const data = JSON.parse(event.data);
            renderResults(data);
            updateTopicVotes(data.results);
        } catch (e) {
            console.error('SSE parse error:', e);
        }
    };

    eventSource.onerror = function() {
        console.error('SSE connection error, will retry automatically...');
        // EventSource will automatically reconnect
    };

    eventSource.onopen = function() {
        console.log('SSE connection established');
    };
}


// Load available topics
async function loadTopics() {
    try {
        const response = await fetch(`${API_BASE}/topics`);
        if (!response.ok) throw new Error('Failed to load topics');
        
        const data = await response.json();
        renderTopics(data.topics);
    } catch (error) {
        showStatus('Failed to load topics: ' + error.message, 'error');
    }
}

// Load voting results
async function loadResults() {
    try {
        const response = await fetch(`${API_BASE}/results`);
        if (!response.ok) throw new Error('Failed to load results');
        
        const data = await response.json();
        renderResults(data);
        
        // Update topics with latest vote counts
        updateTopicVotes(data.results);
    } catch (error) {
        // Silently fail for polling - don't spam user
        console.error('Failed to load results:', error);
    }
}

// Cast a vote
async function castVote(topicId) {
    if (!currentUserId) {
        showStatus('Please sign in first', 'error');
        return;
    }

    const voteBtn = document.querySelector(`[data-topic="${topicId}"]`);
    if (voteBtn) {
        voteBtn.disabled = true;
        voteBtn.textContent = 'Voting...';
    }

    try {
        const requestId = `${currentUserId}:${Date.now()}:${Math.random().toString(36).substring(2, 8)}`;
        
        const response = await fetch(`${API_BASE}/vote`, {
            method: 'POST',
            headers: {
                'Content-Type': 'application/json',
                'X-User-ID': currentUserId,
                'X-Request-ID': requestId,
                'X-Timestamp': Date.now().toString()
            },
            body: JSON.stringify({ topic_id: topicId })
        });

        const data = await response.json();
        
        if (!response.ok) {
            throw new Error(data.message || 'Vote failed');
        }

        if (data.success) {
            currentVote = topicId;
            showStatus(`Successfully voted! 🎉`, 'success');
            renderResults({ results: data.results, total_votes: calculateTotal(data.results), version: data.version });
            loadTopics(); // Refresh topics to show updated vote state
        } else {
            showStatus('Vote already processed', 'info');
        }
    } catch (error) {
        showStatus('Vote failed: ' + error.message, 'error');
    } finally {
        if (voteBtn) {
            voteBtn.disabled = false;
            voteBtn.textContent = 'Vote';
        }
    }
}

// Cancel current vote
async function cancelVote() {
    if (!currentUserId) {
        showStatus('Please sign in first', 'error');
        return;
    }

    try {
        const requestId = `cancel:${currentUserId}:${Date.now()}:${Math.random().toString(36).substring(2, 8)}`;
        
        const response = await fetch(`${API_BASE}/cancel-vote`, {
            method: 'POST',
            headers: {
                'Content-Type': 'application/json',
                'X-User-ID': currentUserId,
                'X-Request-ID': requestId
            }
        });

        const data = await response.json();
        
        if (!response.ok) {
            throw new Error(data.message || 'Cancel failed');
        }

        if (data.success) {
            currentVote = null;
            showStatus('Vote cancelled', 'info');
            renderResults({ results: data.results, total_votes: calculateTotal(data.results), version: data.version });
            loadTopics();
        } else {
            showStatus('No vote to cancel', 'info');
        }
    } catch (error) {
        showStatus('Cancel failed: ' + error.message, 'error');
    }
}

// Render topics
function renderTopics(topics) {
    const container = document.getElementById('topics');
    
    if (!topics || topics.length === 0) {
        container.innerHTML = '<div class="loading">No topics available</div>';
        return;
    }

    container.innerHTML = topics.map(topic => `
        <div class="topic-card ${currentVote === topic.id ? 'voted' : ''}" id="topic-${topic.id}">
            <div class="topic-info">
                <span class="topic-name">${topic.name}</span>
                <span class="topic-id">${topic.id}</span>
            </div>
            <div class="topic-actions">
                <button 
                    class="vote-btn ${currentVote === topic.id ? 'voted' : ''}" 
                    data-topic="${topic.id}"
                    onclick="castVote('${topic.id}')"
                    ${currentVote === topic.id ? 'disabled' : ''}
                >
                    ${currentVote === topic.id ? '✓ Voted' : 'Vote'}
                </button>
                ${currentVote === topic.id ? 
                    `<button class="cancel-btn" onclick="cancelVote()">Cancel</button>` : 
                    ''}
            </div>
        </div>
    `).join('');
}

// Render results with progress bars
function renderResults(data) {
    const container = document.getElementById('results');
    const totalVotesEl = document.getElementById('totalVotes');
    
    if (!data.results || Object.keys(data.results).length === 0) {
        container.innerHTML = '<div class="loading">No votes yet</div>';
        totalVotesEl.textContent = '0';
        return;
    }

    const total = data.total_votes || calculateTotal(data.results);
    totalVotesEl.textContent = total;

    const maxVotes = Math.max(...Object.values(data.results), 1);

    container.innerHTML = Object.entries(data.results).map(([topicId, count]) => {
        const percentage = maxVotes > 0 ? (count / maxVotes) * 100 : 0;
        const displayPercentage = total > 0 ? ((count / total) * 100).toFixed(1) : '0.0';
        
        return `
            <div class="result-bar-container">
                <span class="result-label">${getTopicDisplayName(topicId)}</span>
                <div class="result-bar-wrapper">
                    <div class="result-bar" style="width: ${percentage}%"></div>
                </div>
                <span class="result-count">${count} (${displayPercentage}%)</span>
            </div>
        `;
    }).join('');
}

// Update topic vote counts
function updateTopicVotes(results) {
    if (!results) return;
    
    Object.entries(results).forEach(([topicId, count]) => {
        const topicCard = document.getElementById(`topic-${topicId}`);
        if (topicCard) {
            const nameEl = topicCard.querySelector('.topic-name');
            if (nameEl) {
                // Update name to show count
                const baseName = getTopicDisplayName(topicId);
                if (!nameEl.textContent.includes('(')) {
                    nameEl.textContent = `${baseName}`;
                }
            }
        }
    });
}

// Calculate total votes from results object
function calculateTotal(results) {
    return Object.values(results).reduce((sum, count) => sum + count, 0);
}

// Get display name for topic
function getTopicDisplayName(topicId) {
    const names = {
        'golang': 'Go Programming Language',
        'kubernetes': 'Kubernetes & Cloud Native',
        'microservices': 'Microservices Architecture'
    };
    return names[topicId] || topicId;
}

// Show status message
function showStatus(message, type) {
    const statusEl = document.getElementById('status');
    statusEl.textContent = message;
    statusEl.className = 'status-message ' + type;
    
    // Auto-hide after 5 seconds
    setTimeout(() => {
        statusEl.className = 'status-message';
    }, 5000);
}
