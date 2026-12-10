import mitmproxy.proxy.server_hooks
from mitmproxy.proxy import layer


def next_layer(nextlayer: layer.NextLayer):
    context = nextlayer.context
    tcp_based = context.client.transport_protocol == "tcp"
    if tcp_based and (not context.client.alpn or not context.server.alpn):
        data_client = nextlayer.data_client()
        data_server = nextlayer.data_server()
        # check if client sends PRI
        client_h2 = data_client.startswith(b'PRI * HTTP/2.0\r\n\r\n')
        # Check if server sends HTTP/2 frames
        # HTTP/2 frame header format: 3 bytes length + 1 byte type + 1 byte flags + 4 bytes stream identifier
        server_h2 = len(data_server) >= 9 and len(data_server) >= 9 + int.from_bytes(data_server[:3], 'big') and \
                    data_server[3] == 0x04 and (data_server[4] & 0x01) == 0
        if client_h2 or server_h2:
            # Check if it's an HTTP/2 SETTINGS frame (type=0x04)
            context.client.alpn = b"h2"
            context.server.alpn = b"h2"


class GrpcReplay:
    def __init__(self):
        self.grpc_address = set()

    def request(self, flow: mitmproxy.http.HTTPFlow):
        # Detect gRPC requests
        if (flow.client_conn.alpn == b"h2" and
                flow.server_conn.alpn == b"h2" and
                flow.request.headers.get("content-type") == "application/grpc"):
            # fix errors that occur when replaying gRPC requests.
            self.grpc_address.add(flow.server_conn.address)
            
            # support grpc stream (grpc golang client stream request don't have grpc-timeout header)
            if not flow.request.headers.get("grpc-timeout"):
                flow.response.stream = True

    def server_connect(self, data: mitmproxy.proxy.server_hooks.ServerConnectionHookData):
        # If connecting to a server that has used gRPC before, set ALPN to h2
        if data.server.address in self.grpc_address:
            data.server.alpn = b"h2"


addons = [GrpcReplay()]
